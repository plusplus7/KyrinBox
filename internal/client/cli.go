package client

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"golang.org/x/term"
	"io"
	"kyrinbox/internal/cryptobox"
	"net/http"
	"os"
	"runtime"
	"strings"
)

type CLI struct {
	In         io.Reader
	Out        io.Writer
	Err        io.Writer
	HTTP       *http.Client
	ConfigPath string
	Prompt     func(string, bool) ([]byte, error)
}

// TerminalPrompt opens the controlling terminal, independently of piped payload stdin.
func TerminalPrompt(label string, secret bool) ([]byte, error) {
	name := "/dev/tty"
	if runtime.GOOS == "windows" {
		name = "CONIN$"
	}
	f, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		return nil, errors.New("a controlling terminal is required for secret prompts")
	}
	defer f.Close()
	fmt.Fprint(os.Stderr, label+": ")
	if secret {
		v, e := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(os.Stderr)
		if e != nil {
			return nil, errors.New("cannot read terminal secret")
		}
		return v, nil
	}
	var value []byte
	one := make([]byte, 1)
	for {
		n, e := f.Read(one)
		if n > 0 {
			if one[0] == '\n' {
				return bytesTrimCR(value), nil
			}
			value = append(value, one[0])
			if len(value) > 4096 {
				return nil, errors.New("terminal input too long")
			}
		}
		if e != nil {
			return nil, e
		}
	}
}
func bytesTrimCR(v []byte) []byte {
	if len(v) > 0 && v[len(v)-1] == '\r' {
		return v[:len(v)-1]
	}
	return v
}
func (a *CLI) defaults() error {
	if a.In == nil {
		a.In = os.Stdin
	}
	if a.Out == nil {
		a.Out = os.Stdout
	}
	if a.Err == nil {
		a.Err = os.Stderr
	}
	if a.Prompt == nil {
		a.Prompt = TerminalPrompt
	}
	if a.ConfigPath == "" {
		path, err := DefaultConfigPath()
		if err != nil {
			return err
		}
		a.ConfigPath = path
	}
	return nil
}
func (a *CLI) Run(ctx context.Context, args []string) int {
	if err := a.defaults(); err != nil {
		fmt.Fprintln(a.Err, err)
		return 1
	}
	if err := a.run(ctx, args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintln(a.Err, "kyrin:", err)
		return 1
	}
	return 0
}
func flags(name string, errOut io.Writer) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(errOut)
	return f
}
func (a *CLI) run(ctx context.Context, args []string) error {
	global := flags("kyrin", a.Err)
	server := global.String("server", "", "HTTPS instance origin")
	configPath := global.String("config", a.ConfigPath, "private configuration path")
	if err := global.Parse(args); err != nil {
		return err
	}
	a.ConfigPath = *configPath
	args = global.Args()
	if len(args) == 0 {
		return errors.New("commands: login logout config device send list receive grant delete share claim")
	}
	if args[0] == "version" {
		fmt.Fprintln(a.Out, "kyrin development protocol-v1")
		return nil
	}
	cfg, err := LoadConfig(a.ConfigPath)
	if err != nil {
		return err
	}
	origin := cfg.Origin
	if *server != "" {
		origin = *server
	}
	if origin == "" {
		origin = "https://localhost"
	}
	c, err := New(origin, a.HTTP)
	if err != nil {
		return err
	}
	if c.Origin == cfg.Origin {
		c.Credential = cfg.Credential
		c.CredentialKind = cfg.CredentialKind
		c.Account = cfg.Account
	}
	switch args[0] {
	case "config":
		if len(args) == 2 && args[1] == "show" {
			return json.NewEncoder(a.Out).Encode(struct {
				Origin      string `json:"origin"`
				Account     string `json:"account"`
				KeyPath     string `json:"key_path"`
				Fingerprint string `json:"fingerprint"`
				Root        string `json:"root"`
				Epoch       int64  `json:"epoch"`
			}{cfg.Origin, cfg.Account, cfg.KeyPath, cfg.Fingerprint, cfg.Pin.Root, cfg.Pin.Epoch})
		}
		if len(args) == 3 && args[1] == "server" {
			next, err := New(args[2], a.HTTP)
			if err != nil {
				return err
			}
			if next.Origin != cfg.Origin {
				cfg = Config{Origin: next.Origin}
			}
			return SaveConfig(a.ConfigPath, cfg)
		}
		return errors.New("usage: config show | config server HTTPS_ORIGIN")
	case "share":
		f := flags("share", a.Err)
		file := f.String("file", "", "UTF-8 input file")
		link := f.Bool("link", false, "print fragment receipt link")
		deleteFile := f.String("delete-secret-file", "", "new private file for anonymous deletion credential")
		qrFile := f.String("qr", "", "new receipt QR PNG file")
		if err = f.Parse(args[1:]); err != nil {
			return err
		}
		if f.NArg() != 0 {
			return errors.New("share accepts payload from stdin or --file")
		}
		deleteTarget, err := reserveOutput(*deleteFile)
		if err != nil {
			return err
		}
		defer deleteTarget.abort()
		qrTarget, err := reserveOutput(*qrFile)
		if err != nil {
			return err
		}
		defer qrTarget.abort()
		text, err := a.input(*file)
		if err != nil {
			return err
		}
		defer clear(text)
		shared, err := c.Share(ctx, text)
		if err != nil {
			return err
		}
		if deleteTarget != nil {
			if err = deleteTarget.write([]byte(shared.DeleteCredential + "\n")); err != nil {
				return err
			}
		}
		if qrTarget != nil {
			image, err := shared.Receipt.QR()
			if err != nil {
				return err
			}
			if err = qrTarget.write(image); err != nil {
				return err
			}
		}
		if *link {
			fmt.Fprintln(a.Out, shared.Receipt.Link())
		} else {
			fmt.Fprintln(a.Out, shared.Receipt.Text())
		}
		return nil
	case "claim":
		f := flags("claim", a.Err)
		output := f.String("output", "", "new plaintext output file")
		receiptFile := f.String("receipt-file", "", "receipt from private file (otherwise non-echo terminal)")
		if err = f.Parse(args[1:]); err != nil {
			return err
		}
		if f.NArg() != 0 {
			return errors.New("enter receipt via prompt or --receipt-file")
		}
		outputTarget, err := reserveOutput(*output)
		if err != nil {
			return err
		}
		defer outputTarget.abort()
		var value []byte
		if *receiptFile != "" {
			value, err = readBoundedFile(*receiptFile, 4096)
		} else {
			value, err = a.Prompt("Receipt", true)
		}
		if err != nil {
			return err
		}
		defer clear(value)
		fmt.Fprintln(a.Err, "Claim consumes the share before delivery; an interrupted response may be unrecoverable. No automatic retry.")
		text, err := c.Claim(ctx, string(value), func(origin string) bool {
			answer, e := a.Prompt("Receipt uses "+origin+"; connect? Type yes", false)
			return e == nil && strings.TrimSpace(string(answer)) == "yes"
		})
		if err != nil {
			return err
		}
		defer clear(text)
		if outputTarget != nil {
			return outputTarget.write(text)
		}
		return writeOutput(a.Out, "", text)
	case "delete":
		if len(args) > 1 && args[1] == "--share" {
			f := flags("delete", a.Err)
			id := f.String("share", "", "one-time share ID")
			secretFile := f.String("delete-secret-file", "", "private deletion credential file (otherwise account owner)")
			if err = f.Parse(args[1:]); err != nil {
				return err
			}
			if *id == "" || f.NArg() != 0 {
				return errors.New("usage: delete --share SHARE_ID [--delete-secret-file PATH]")
			}
			credential := c.Credential
			if *secretFile != "" {
				raw, e := readBoundedFile(*secretFile, 4096)
				if e != nil {
					return e
				}
				defer clear(raw)
				credential = strings.TrimSpace(string(raw))
			}
			if credential == "" {
				return errors.New("account login or --delete-secret-file is required")
			}
			return c.DeleteShare(ctx, *id, credential)
		}
		return a.accountCommand(ctx, c, &cfg, args)
	default:
		return a.accountCommand(ctx, c, &cfg, args)
	}
}
func (a *CLI) input(path string) ([]byte, error) {
	if path != "" {
		return readBoundedFile(path, cryptobox.MaxText)
	}
	if f, ok := a.In.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprintln(a.Err, "Enter UTF-8 text; end with EOF (Ctrl-D on Unix, Ctrl-Z then Enter on Windows).")
	}
	return boundedRead(a.In, cryptobox.MaxText)
}
func boundedRead(r io.Reader, max int64) ([]byte, error) {
	v, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(v)) > max {
		clear(v)
		return nil, errors.New("input exceeds size limit")
	}
	return v, nil
}
func readBoundedFile(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open input file")
	}
	defer f.Close()
	return boundedRead(f, max)
}
func writeOutput(w io.Writer, path string, text []byte) error {
	if path == "" {
		_, err := w.Write(text)
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("cannot create output file; existing files are never overwritten")
	}
	_, err = f.Write(text)
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}

// outputTarget reserves a private new file before any consumptive request.
type outputTarget struct {
	file     *os.File
	path     string
	complete bool
}

func reserveOutput(path string) (*outputTarget, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, errors.New("cannot create output file; existing files are never overwritten")
	}
	return &outputTarget{file: f, path: path}, nil
}
func (o *outputTarget) abort() {
	if o == nil || o.complete {
		return
	}
	o.file.Close()
	os.Remove(o.path)
}
func (o *outputTarget) write(text []byte) error {
	_, err := o.file.Write(text)
	if closeErr := o.file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		o.complete = true
	}
	return err
}
