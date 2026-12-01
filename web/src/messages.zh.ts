// Only application-owned interface copy belongs here. User content stays literal.
export const chinese: Record<string, string> = {
  "Entry deleted globally.": "条目已从所有设备删除。",
  "Device revoked.": "设备已撤销授权。",
  "Device trust reset for future entries.": "已为后续条目重置设备信任。",
  "Choose a valid UTF-8 text file.": "请选择有效的 UTF-8 文本文件。",
  "Working…": "正在处理…",
  Cancel: "取消",
  "Delete entry globally": "全局删除条目",
  "Entry deleted, but the list could not be refreshed. {detail}":
    "条目已删除，但无法刷新列表。{detail}",
  "Grant only the selected entry {id} to the active device {fingerprint}?":
    "仅将选中的条目 {id} 授权给有效设备 {fingerprint}？",

  "Welcome to KyrinBox": "欢迎使用 KyrinBox",
  "QQ profile photo": "QQ 头像",
  "Signed in with QQ": "已通过 QQ 登录",
  "Your account is ready. Add your device's SSH public key to start receiving encrypted text.":
    "账号已就绪。添加设备的 SSH 公钥，即可开始接收加密文本。",
  "Manage devices": "管理设备",
  "Open inbox": "打开收件箱",
  "QQ sign-in setup in progress.": "QQ 登录接入中。",
  "QQ sign-in is not enabled yet. Website application review and server configuration are still in progress.":
    "QQ 登录尚未启用，网站应用审核与服务器配置仍在进行中。",
  "Text to save": "文本内容",
  "UTF-8 text, up to 1 MiB.": "UTF-8 文本，最大 1 MiB。",
  "Enter text or choose a UTF-8 text file.":
    "请输入文本或选择 UTF-8 文本文件。",

  "Inbox collections": "收件箱内容",
  "Text entries": "文本条目",
  "One-time shares": "一次性分享",
  "No saved text yet": "还没有文本条目",
  "Choose New text to add an entry.": "选择“新建文本”添加条目。",
  "No one-time shares.": "还没有一次性分享。",
  "Loading shares…": "正在加载分享…",
  "Shares could not be loaded": "无法加载分享",

  Devices: "设备",
  "Registered devices": "已登记设备",
  "Add a device": "添加设备",
  "SSH public key": "SSH 公钥",
  "Add public key": "添加公钥",
  "Public key added.": "公钥已添加。",
  "No public keys yet": "还没有公钥",
  "Add a public key to receive new text on that device.":
    "添加公钥，让该设备接收之后的新文本。",
  "Paste one public key. Never paste a private key.":
    "粘贴一条公钥，请勿粘贴私钥。",
  "ssh-ed25519 AAAA… or ssh-rsa AAAA…": "ssh-ed25519 AAAA… 或 ssh-rsa AAAA…",
  "Enter a device name.": "请输入设备名称。",
  Active: "有效",
  Revoked: "已撤销",
  Pending: "待处理",

  Create: "新建",
  "New text": "新建文本",
  "Back to inbox": "返回收件箱",
  "Text saved.": "文本已保存。",
  About: "关于",
  "Technical background": "技术背景",
  "Encryption and keys": "加密与密钥",
  "Receiving public keys": "接收公钥",
  "Storage and retention": "存储与保留时间",
  "Approve only the terminal request you started yourself.":
    "只批准由你本人发起的终端请求。",
  "Text is encrypted locally with AES-256-GCM. A separate age envelope protects the content key for each receiving SSH public key.":
    "文本在本地通过 AES-256-GCM 加密，再为每个接收 SSH 公钥生成独立的 age 密钥信封。",
  "Supported keys: Ed25519 and RSA of at least 2048 bits. An encrypted private key still needs its existing passphrase.":
    "支持 Ed25519 和至少 2048 位的 RSA 密钥。已加密的私钥仍需输入原有口令。",
  "The account owner adds public keys in the browser. New keys receive future text immediately; an old authorized key must explicitly grant selected history.":
    "账号所有者在网页添加公钥。新公钥立即接收之后的文本；历史条目仍需由持有授权的旧密钥逐条重新分享。",
  "Future recipients are trusted through your account and this website. A compromised account or server could add a receiving key for new text.":
    "之后文本的接收公钥由账号和网站管理。账号或服务器被控制时，攻击者可能插入公钥接收新文本。",
  "Permanent inbox entries remain until you delete them. One-time shares expire after 72 hours and can be collected once, after the sender has gone offline.":
    "收件箱条目一直保留，直到主动删除。一次性分享在 72 小时后过期，只能领取一次，发送端无需保持在线。",
  "The relay stores ciphertext and operational metadata. It cannot recover a lost SSH private key or a lost share receipt.":
    "中转服务保存密文和管理所需的条目信息，无法找回丢失的 SSH 私钥或分享领取码。",

  "invalid instance origin": "服务地址无效",
  "invalid origin port": "服务地址的端口无效",
  "HTTPS required": "服务地址必须使用 HTTPS",
  "Failed to fetch": "无法连接服务器，请检查网络后重试",
  "Load failed": "加载失败，请检查网络后重试",
  "invalid receipt format": "领取码格式无效",
  "expected 12 random words": "领取码需要完整的 12 个随机单词",
  "unknown receipt word": "领取码包含无法识别的单词",
  "invalid receipt link": "领取链接无效",
  "invalid share identifier": "分享 ID 无效",
  "receipt origin mismatch": "领取码的服务地址不匹配",
  "share authentication failed": "分享完整性验证失败",
  "share binding mismatch": "分享绑定信息不匹配",
  "invalid share binding": "分享绑定信息无效",
  "expected bounded UTF-8 text": "请输入大小符合限制的 UTF-8 文本",
  "expected bounded UTF-8 text and recipients":
    "请输入大小符合限制的 UTF-8 文本，并指定接收设备",
  "invalid UTF-8 text": "文本不是有效的 UTF-8 编码",
  "invalid text": "文本无效",
  "C++ SSH core unavailable": "C++ SSH 模块不可用",
  "C++ SSH operation failed": "C++ SSH 操作失败",
  "RSA key too small": "RSA 密钥长度不足",
  "RSA must be at least 2048 bits": "RSA 密钥长度至少需要 2048 位",
  "SSH identity is closed": "SSH 身份已锁定",
  "SSH key is closed": "SSH 密钥已锁定",
  "SSH message too large": "SSH 签名消息过大",
  "SSH public key too large": "SSH 公钥过大",
  "SSH recipient is closed": "SSH 接收密钥已锁定",
  "cannot parse or unlock supported SSH key": "无法解析或解锁受支持的 SSH 密钥",
  "changed fingerprint": "设备指纹已变化",
  "confirmation requires an active paired device":
    "确认码需要由有效的配对设备生成",
  "device confirmation is too large": "设备确认码过长",
  "duplicate member": "设备名单中存在重复设备",
  "envelope binding mismatch": "密钥信封的绑定信息不匹配",
  "envelope too large": "密钥信封过大",
  "expected one SSH public key": "请提供一个 SSH 公钥",
  "file key too large": "内容密钥过大",
  "grant instance mismatch": "历史授权的服务地址不匹配",
  "grant requires active trusted devices": "历史授权需要有效且可信的设备",
  "grant signer mismatch": "历史授权的签名设备不匹配",
  "historical grant binding mismatch": "历史授权的绑定信息不匹配",
  "invalid RSA verification key": "RSA 验证公钥无效",
  "invalid SSH age recipient block": "SSH 接收者信息块无效",
  "invalid SSH key": "SSH 密钥无效",
  "invalid SSH key wrapping input": "密钥封装输入无效",
  "invalid SSH public key": "SSH 公钥无效",
  "invalid SSH signature": "SSH 签名无效",
  "invalid SSH signature algorithm": "SSH 签名算法无效",
  "invalid SSH signing input": "SSH 签名输入无效",
  "invalid SSH verification key": "SSH 验证公钥无效",
  "invalid X25519 ephemeral public key": "临时 X25519 公钥无效",
  "invalid body version or identifier": "正文版本或条目 ID 无效",
  "invalid bootstrap": "设备初始化信息无效",
  "invalid encrypted body": "加密正文无效",
  "invalid envelope": "密钥信封无效",
  "invalid historical grant": "历史授权无效",
  "invalid key envelope": "密钥信封无效",
  "invalid key envelope ciphertext": "密钥信封密文无效",
  "invalid key envelope plaintext": "密钥信封内容无效",
  "invalid membership chain": "设备成员链无效",
  "invalid membership event": "设备成员记录无效",
  "invalid publication signature": "条目发布签名无效",
  "invalid root signature": "设备信任链的初始签名无效",
  "invalid signature": "签名无效",
  "key envelope plaintext too large": "密钥信封内容过大",
  "locked: import a matching key locally": "已锁定，请先在本地导入对应密钥",
  "membership append backdated into observed history":
    "设备成员记录被插入已确认的历史中",
  "membership fork": "设备成员链出现分歧",
  "missing authenticated historical grant": "缺少经过验证的历史授权",
  "missing publication signature": "缺少条目发布签名",
  "native SSH key wrap failed": "本地 SSH 密钥封装失败",
  "native SSH signature failed": "本地 SSH 签名失败",
  "native age envelope authentication failed": "本地 age 密钥信封验证失败",
  "native age envelope encryption failed": "本地 age 密钥信封加密失败",
  "observed membership state changed": "已确认的设备成员状态发生变化",
  "observed revocation omitted": "设备名单遗漏了已确认的撤销记录",
  "observed revoked member revived": "已撤销设备被重新启用",
  "observed revoked signer added member": "已撤销的签名设备添加了成员",
  "publication binding mismatch": "条目发布的绑定信息不匹配",
  "trust root changed or observed rollback":
    "设备信任信息已变化，或检测到历史回退",
  "unapproved active key": "存在未经批准的有效密钥",
  "unapproved member": "存在未经批准的设备",
  "unknown local operation": "无法识别的本地操作",
  "unknown publication provenance": "无法识别的条目来源",
  "unsigned publication carries unexpected signature":
    "无签名条目携带了异常签名",
  "unsupported SSH key": "不支持此 SSH 密钥类型",
  "unsupported SSH key; use Ed25519 or RSA >=2048":
    "不支持此 SSH 密钥，请使用 Ed25519 或至少 2048 位的 RSA 密钥",
  "unsupported SSH recipient": "不支持此 SSH 接收密钥",
  "unsupported SSH verification key": "不支持此 SSH 验证公钥",
  "unsupported identity": "不支持此密钥身份",
  "untrusted publication signer": "条目发布的签名设备不可信",
  "untrusted signer": "签名设备不可信",
  "Skip to content": "跳至正文",
  "Text between your devices": "在你的设备之间传递文本",
  Main: "主导航",
  Workspace: "工作区",
  Inbox: "收件箱",
  "Devices & trust": "设备与信任",
  "Local decryption": "本地解密",
  "One-time transfer": "一次性传递",
  "One-time share": "一次性分享",
  "Receive a share": "领取分享",
  Settings: "设置",
  Account: "账号",
  "Connected instance": "当前服务",
  "Your keys stay on your devices.": "密钥始终由你的设备保管。",
  Menu: "导航",
  "Checking session…": "正在检查登录状态…",
  "Could not check your session.": "无法检查登录状态。",
  Retry: "重试",
  "Text relay": "文本中转",
  "Client-side encryption": "客户端加密",
  "Lock and clear": "锁定并清除",
  "Encrypted here. Stored as ciphertext.": "在本地加密，以密文保存。",
  "Account access never recovers a lost private key.":
    "登录账号无法找回丢失的私钥。",
  "Manage your devices and encrypted entries. Signing in does not unlock their contents.":
    "管理设备和加密条目。登录账号不会解锁正文。",
  "Account connected": "账号已登录",
  "Sign in to this instance": "登录当前服务",
  "Account ID": "账号 ID",
  "This account can manage metadata, devices and deletion. Your SSH keys are still required to read encrypted text.":
    "账号可管理条目信息、设备和删除操作。阅读加密文本仍需对应的 SSH 私钥。",
  "Sign out": "退出登录",
  "Connect a terminal": "连接终端",
  "Run kyrin login on your terminal, then approve the exact code it displays. Nothing is approved automatically.":
    "在终端运行 kyrin login，再核对并批准终端显示的授权码。系统不会自动批准。",
  "Terminal approval code": "终端授权码",
  "Only approve a login you started yourself.": "只批准由你本人发起的登录。",
  "Approve terminal login": "批准终端登录",
  "Enter the approval code shown by your terminal.": "请输入终端显示的授权码。",
  "Terminal login approved.": "终端登录已批准。",
  "Terminal approval code: {code}. After signing in, paste this code on the Account screen to approve your terminal.":
    "终端授权码：{code}。登录后，在账号页面粘贴此码以批准终端登录。",
  "Continue with {provider}": "使用 {provider} 登录",
  "Account sign-in is not configured on this instance. Anonymous sharing remains available.":
    "当前服务尚未配置账号登录。仍可匿名使用一次性分享。",
  "Choose the access you need": "选择你需要的使用方式",
  "Account access": "账号权限",
  "List entries, manage paired devices and delete stored ciphertext.":
    "查看条目列表、管理配对设备和删除已保存的密文。",
  "Your SSH key": "你的 SSH 密钥",
  "Unlock text locally. The server cannot recover a lost key.":
    "在本地解锁文本。服务器无法找回丢失的密钥。",
  "No account": "无需账号",
  "Send or receive a one-time encrypted share with its full receipt.":
    "使用完整领取码发送或领取一次性加密分享。",
  "Share without an account": "匿名分享",
  "Encrypted inbox": "加密收件箱",
  "A shared inbox for your paired devices. Text stays encrypted until you unlock it locally.":
    "所有配对设备共享的收件箱。文本需在本地解锁后才能阅读。",
  "Send a text file": "发送文本文件",
  "Encrypt for your active devices. Entries stay until you delete them.":
    "为有效配对设备加密。条目一直保留，直到你主动删除。",
  "UTF-8 text file": "UTF-8 文本文件",
  "Encrypt and upload": "加密并上传",
  "Choose a UTF-8 text file.": "请选择 UTF-8 文本文件。",
  "Text must be at most 1 MiB.": "文本大小不能超过 1 MiB。",
  "Encrypted account upload saved. Publication: unsigned-account.":
    "加密条目已保存。发布类型：unsigned-account（账号上传，未经设备签名）。",
  "Receiving devices confirmed for this browser context.":
    "已在当前浏览器页面确认接收设备。",
  "Confirm receiving devices before uploading. ": "上传前请先确认接收设备。",
  "Verify upload recipients": "确认接收设备",
  "Browser uploads are not device-signed.": "浏览器上传不带设备签名。",
  Entries: "文本条目",
  "Permanent storage": "长期保存",
  "Loading encrypted entries…": "正在加载加密条目…",
  "{count} entry · No expiry": "{count} 条 · 不过期",
  "{count} entries · No expiry": "{count} 条 · 不过期",
  "Your inbox is ready": "收件箱已就绪",
  "Send a text file from this browser or use kyrin send on a paired terminal.":
    "在浏览器发送文本文件，或在已配对的终端运行 kyrin send。",
  "Encrypted entries": "加密条目",
  "Entry / created": "条目 / 创建时间",
  Size: "大小",
  Publication: "发布类型",
  Actions: "操作",
  "Device-signed": "设备签名",
  "Account upload · unsigned": "账号上传 · 无设备签名",
  "Unlock locally": "本地解锁",
  "Delete globally": "从所有设备删除",
  "Delete this encrypted entry for every device? Downloaded copies cannot be erased.":
    "确定为所有设备删除此加密条目？已下载的副本无法清除。",
  "Entries could not be loaded": "无法加载条目",
  "Check the connection to your instance, then open Inbox to try again.":
    "请检查与当前服务的连接，再打开收件箱重试。",
  "Your one-time shares": "你的一次性分享",
  "No active one-time shares. Create a share when you want someone to collect text once.":
    "暂无有效的一次性分享。需要让他人领取一次文本时，可以新建分享。",
  "Expires {date} · {size}": "到期时间：{date} · {size}",
  "Delete share": "删除分享",
  "Manage the SSH keys that receive your text. Compare fingerprints before admitting a new device.":
    "管理用于接收文本的 SSH 密钥。接纳新设备前，请先核对指纹。",
  "Loading devices…": "正在加载设备…",
  "Could not load devices. {detail}": "无法加载设备。{detail}",
  "Paired devices": "配对设备",
  "{count} device": "{count} 台设备",
  "{count} devices": "{count} 台设备",
  "Pair a device": "配对设备",
  "No devices paired": "尚未配对设备",
  "Pair a device with your SSH key to start a permanent encrypted inbox.":
    "使用 SSH 密钥配对一台设备，即可使用长期保存的加密收件箱。",
  "Unnamed device": "未命名设备",
  active: "有效",
  pending: "待批准",
  revoked: "已撤销",
  "Public key": "公钥",
  "Copy public key": "复制公钥",
  "Device name": "设备名称",
  Rename: "重命名",
  "Device renamed.": "设备已重命名。",
  "Revoke device": "撤销设备",
  "Revoke this device? Future access is denied; existing copies remain readable.":
    "确定撤销此设备？它将无法继续访问服务，但仍能阅读已有副本。",
  "Pair another device": "配对另一台设备",
  "Pair your first device": "配对第一台设备",
  "Run these commands on the device you want to pair. Its private key stays on that device.":
    "在待配对的设备上运行以下命令。私钥保留在该设备上。",
  "Pairing commands": "配对命令",
  "Copy pairing commands": "复制配对命令",
  "On any existing paired device, run kyrin device trust-code > devices.confirmation. Copy that public file to the new terminal through a trusted channel, then run the commands above. Ask an existing device to approve the new fingerprint using kyrin device approve.":
    "在任一已配对设备上运行 kyrin device trust-code > devices.confirmation。通过可信渠道把这个公开文件传到新终端，再运行上面的命令。随后由已有设备运行 kyrin device approve，批准新设备的指纹。",
  "New devices receive future entries. An old device must explicitly grant any history they should read.":
    "新设备可接收之后的条目。若要阅读历史条目，需要旧设备主动重新分享。",
  "Check the fingerprint printed by the CLI before confirming first-device bootstrap. Use the matching private-key file, not its .pub file.":
    "初始化第一台设备前，请核对 CLI 显示的指纹。选择对应的私钥文件，而不是 .pub 公钥文件。",
  "Confirm receiving devices": "确认接收设备",
  "Run this on any paired terminal, then paste its public confirmation code below. No private key is needed.":
    "在任一已配对终端运行此命令，再粘贴生成的公开确认码。此处无需提供私钥。",
  "Copy directly from a terminal you trust. A code supplied by this server cannot establish trust.":
    "请直接从可信终端复制确认码。仅凭当前服务器提供的码，无法建立信任。",
  "Device confirmation code": "设备确认码",
  "Receiving devices verified in this tab.": "已在当前标签页验证接收设备。",
  "Not confirmed in this tab yet.": "当前标签页尚未确认接收设备。",
  "Confirm devices": "确认设备",
  "Receiving devices verified for this browser context.":
    "已在当前浏览器页面验证接收设备。",
  "Pair your first device before confirming receiving devices.":
    "请先配对第一台设备，再确认接收设备。",
  "Revocation blocks future server access. It cannot erase text or ciphertext already downloaded.":
    "撤销会阻止后续服务器访问，但无法清除已下载的文本或密文。",
  "Reset device trust": "重置设备信任",
  "Use this only when all active keys are lost. Reset starts a future-only epoch; old history remains locked without its original keys.":
    "仅在所有有效密钥均丢失时使用。重置只对后续条目生效；没有原密钥，历史条目仍无法解锁。",
  "Type RESET to start a new trust epoch": "输入 RESET 以开始新的信任周期",
  "Reset trust for future entries": "为后续条目重置信任",
  "Type RESET to confirm.": "请输入 RESET 以确认。",
  "All old history remains locked without old keys. Start a future-only trust epoch?":
    "没有旧密钥，历史条目仍将锁定。确定开始仅对后续条目生效的新信任周期？",
  "Temporary local decryption": "临时本地解密",
  "Your key unlocks text on this device. Nothing is decrypted by signing in alone.":
    "使用你的密钥在当前设备解锁文本。仅登录账号无法解密。",
  "Unlock a local key": "解锁本地密钥",
  "Use the installed CLI by default. Import here only on a browser and instance you trust.":
    "建议优先使用已安装的 CLI。仅在你信任的浏览器和服务中导入私钥。",
  "This page and its server-supplied JavaScript can read any key you import. A malicious or compromised page can steal that key. Keys and passphrases are never intentionally persisted. Lock, navigation and logout clear displayed text and terminate the crypto worker; browser memory zeroization is not guaranteed.":
    "此页面及服务器提供的 JavaScript 可以读取你导入的私钥。恶意或被入侵的页面可能窃取私钥。界面不会主动持久保存密钥或口令。锁定、切换页面或退出登录会清除显示的文本并终止加密 Worker，但无法保证浏览器内存被完全清零。",
  "I understand the browser trust requirement": "我已了解浏览器信任风险",
  "SSH private key file": "SSH 私钥文件",
  "Private key passphrase": "私钥口令",
  Locked: "已锁定",
  locked: "已锁定",
  "grant available": "已有阅读授权",
  "locked history": "历史条目已锁定",
  "Import key locally": "在本地导入密钥",
  "Read and acknowledge the browser trust requirement.":
    "请阅读并确认浏览器信任风险。",
  "Choose an SSH private key file.": "请选择 SSH 私钥文件。",
  "Private key file is too large.": "私钥文件过大。",
  "Unlocked locally · {fingerprint}": "已在本地解锁 · {fingerprint}",
  "Read an encrypted entry": "阅读加密条目",
  "No encrypted entries": "暂无加密条目",
  "Send text to your inbox before opening it here.":
    "先向收件箱发送文本，再在此处打开。",
  "Encrypted entry": "加密条目",
  "Choose an encrypted entry": "请选择加密条目",
  "This entry is unavailable.": "此条目不可用。",
  "This entry is unavailable. Choose another encrypted entry.":
    "此条目不可用。请选择其他加密条目。",
  "Import a matching active device key to see whether this history has a grant.":
    "导入对应的有效设备密钥，查看是否已有此历史条目的阅读授权。",
  "Decrypted text": "解密后的文本",
  "Locked until explicitly decrypted.": "在主动解密前保持锁定。",
  "Decrypt selected entry locally": "在本地解密所选条目",
  "Import a matching key locally first.": "请先在本地导入对应密钥。",
  "Import a matching private key locally first.": "请先在本地导入对应私钥。",
  "Select an entry.": "请选择条目。",
  "Locked history — this device has no grant. Use an authorized old device to re-share this entry.":
    "历史条目已锁定：此设备没有阅读授权。请使用有权限的旧设备重新分享。",
  "Locked history: no envelope for this key.":
    "历史条目已锁定：没有为此密钥加密的信封。",
  "Decrypted locally. Device-signed publication.":
    "已在本地解密。此条目带有设备签名。",
  "Decrypted locally. Unsigned account publication; no device sender authentication.":
    "已在本地解密。此条目为无设备签名的账号上传，无法验证发送设备身份。",
  "Grant selected history": "分享所选历史条目",
  "An authorized old device can explicitly re-share only this selected entry. Newly paired keys cannot decrypt earlier history automatically.":
    "有权限的旧设备可主动重新分享所选条目。新配对的密钥不会自动获得历史条目的解密权限。",
  "Recipient device": "接收设备",
  "Grant selected entry to device": "向设备分享所选条目",
  "Import an authorized old device key first.": "请先导入有权限的旧设备密钥。",
  "Target device is no longer active.": "目标设备已失效。",
  "Grant this entry to {fingerprint}?": "确定向 {fingerprint} 分享此条目？",
  "This key has no grant for the selected history.":
    "此密钥没有所选历史条目的阅读授权。",
  "Selected history grant saved; encrypted body unchanged.":
    "所选历史条目的授权已保存，加密正文未改变。",
  "One-time encrypted share": "一次性加密分享",
  "Leave text for someone to collect once. No account, paired device or sender online required.":
    "留下文本供他人领取一次。无需账号或配对设备，发送后无需保持在线。",
  "Paste a note, a command, or a snippet of text…": "粘贴笔记、命令或一段文本…",
  "Share text": "分享文本",
  "Plain text · UTF-8": "纯文本 · UTF-8",
  "Encrypted on this device": "在当前设备加密",
  "0 bytes / 1 MiB": "0 字节 / 1 MiB",
  "{bytes} bytes / 1 MiB": "{bytes} 字节 / 1 MiB",
  "{bytes} bytes": "{bytes} 字节",
  "Encrypt and create share": "加密并创建分享",
  "Share ready": "分享已就绪",
  "Save the full receipt now. Anyone with it can collect this share once. The server cannot recover it.":
    "请立即保存完整领取码。持有码的人可以领取一次分享，服务器无法找回领取码。",
  "Full receipt": "完整领取码",
  "Receipt link": "领取链接",
  "Copy is unavailable. Select and copy the receipt above.":
    "无法自动复制，请选中并手动复制上面的领取码。",
  "Receipt copied. Share it only through a trusted channel.":
    "领取码已复制，请仅通过可信渠道分享。",
  "Copy full receipt": "复制完整领取码",
  "Copy link": "复制链接",
  "Create another share": "再创建一个分享",
  "Keep a cancellation credential": "保存取消凭据",
  "Anonymous deletion credential": "匿名删除凭据",
  "Save this separate credential if you may need to cancel the share after leaving this page.":
    "如需离开此页面后取消分享，请单独保存此凭据。",
  "Cancel this share": "取消此分享",
  "Share unavailable.": "分享不可用。",
  "Share cancelled.": "分享已取消。",
  "Share encrypted and saved. Copy the receipt before leaving this page.":
    "分享已加密保存，离开页面前请复制领取码。",
  "QR code containing the full secret receipt link":
    "包含完整秘密领取链接的二维码",
  "Same receipt. Scan on another device.":
    "与领取码内容相同，可用另一台设备扫描。",
  "QR unavailable. Use the full receipt or link instead.":
    "二维码不可用，请使用完整领取码或链接。",
  "Expires after 72 hours. Can be claimed once.":
    "72 小时后过期，仅可领取一次。",
  "How delivery works": "如何传递",
  "Encrypt here": "本地加密",
  "Your text is encrypted in this browser before it reaches the relay.":
    "文本在当前浏览器中加密后，再上传到中转服务。",
  "Pass on the receipt": "传递领取码",
  "Send all 12 words, the full link or the QR through a trusted channel.":
    "通过可信渠道发送全部 12 个单词、完整链接或二维码。",
  "Collect once": "领取一次",
  "The recipient decrypts locally. Interrupted delivery can lose the share.":
    "接收方在本地解密。传输中断可能导致分享丢失。",
  "Keep permanent text in your paired-device inbox instead.":
    "需要长期保存的文本，请放入配对设备共享的收件箱。",
  "Receive an encrypted share": "领取加密分享",
  "Use the full receipt to collect text once. Opening this page does not consume the share.":
    "使用完整领取码领取一次文本。打开页面不会消耗分享。",
  "Enter your receipt": "输入领取码",
  "Full receipt or receipt link": "完整领取码或领取链接",
  "Paste the complete word receipt or /receive# link":
    "粘贴完整的单词领取码或 /receive# 链接",
  "Keep the server address, share ID and all twelve words together.":
    "请保留服务器地址、分享 ID 和全部 12 个单词。",
  "Receipt from another instance?": "领取码来自其他服务？",
  "Confirm the destination shown after the receipt is checked.":
    "核验领取码后，请确认显示的目标服务地址。",
  "I confirm contacting the foreign receipt instance without account credentials":
    "我确认访问领取码指定的其他服务，且不向其发送账号凭据",
  "One claim only. An interrupted delivery can permanently lose the share; claims are never retried automatically.":
    "只能领取一次。传输中断可能导致分享永久丢失；系统不会自动重试领取。",
  "Consume and decrypt once": "领取并解密一次",
  "This claim was already attempted. No automatic retry is available.":
    "已尝试领取此分享，不会自动重试。",
  "Destination: {origin}": "目标服务：{origin}",
  "Receipt points to {origin}. Confirm the foreign instance before contacting it.":
    "领取码指向 {origin}，请先确认是否访问该外部服务。",
  "Share unavailable. It may be consumed, expired, or deleted.":
    "分享不可用，可能已被领取、过期或删除。",
  "Share ciphertext is too large.": "分享密文过大。",
  "Collected and decrypted": "已领取并解密",
  "Save this text now. This receipt cannot be used to collect it again.":
    "请立即保存文本。此领取码无法再次使用。",
  "Copy decrypted text": "复制解密文本",
  "Receive another share": "领取另一个分享",
  "Consumed and decrypted locally. Save your text now. No retry is possible.":
    "已领取并在本地解密。请立即保存文本，无法再次领取。",
  "Before you collect": "领取前须知",
  "Opening is safe": "打开不会消耗分享",
  "Links and previews do not consume a share. You choose when to collect it.":
    "打开链接和预览不会消耗分享。由你决定何时领取。",
  "Consuming is final": "领取不可撤销",
  "The relay releases ciphertext at most once. A failed delivery may lose it.":
    "中转服务最多释放一次密文。传输失败可能导致分享丢失。",
  "Save the result": "保存结果",
  "Decryption happens here. Locking or leaving clears the displayed text.":
    "解密在当前设备完成。锁定或离开页面会清除显示的文本。",
  "Copy is unavailable. Select the text and copy it manually.":
    "无法自动复制，请选中文本并手动复制。",
  "Copied to clipboard.": "已复制到剪贴板。",
  "Operation failed. Try again.": "操作失败，请重试。",
  "Operation failed: {detail}": "操作失败：{detail}",
  "Request rejected ({status}).": "请求被拒绝（{status}）。",
  "Storage quota reached. Delete unused ciphertext or ask the instance operator to increase capacity.":
    "存储配额已满。请删除不再需要的密文，或联系服务管理员增加容量。",
  "Roster changed. Refresh and verify the current device roster before publishing.":
    "设备名单已变化。发布前请刷新并重新验证当前设备名单。",
  "Sign in to manage your account.": "请先登录，再管理账号。",
  "Resource unavailable. It may have been consumed, expired, or deleted.":
    "资源不可用，可能已被领取、过期或删除。",
  "Invalid metadata response.": "服务器返回的条目信息无效。",
  "Metadata pagination repeated a cursor. Refresh the page.":
    "条目分页返回了重复位置，请刷新页面。",
  "Metadata listing exceeds the browser limit. Use the CLI to manage this account.":
    "条目数量超过浏览器处理上限，请使用 CLI 管理此账号。",
  "Device challenge scope mismatch.": "设备验证请求的作用范围不匹配。",
  "Selected entry binding mismatch.": "所选条目的绑定信息不匹配。",
  "Roster account or instance mismatch.": "设备名单的账号或服务地址不匹配。",
  "Confirm receiving devices using a code from any paired terminal first.":
    "请先使用任一已配对终端生成的确认码，确认接收设备。",
  "Locked. Imported keys, displayed plaintext and receipt references cleared.":
    "已锁定。已清除导入的密钥、显示的明文和领取码引用。",
  "invalid device confirmation code": "设备确认码无效",
  "device confirmation belongs to another account or server":
    "设备确认码属于其他账号或服务器",
  "confirmation device is no longer active; use another paired device":
    "生成确认码的设备已失效，请使用其他已配对设备",
  "cannot unlock SSH private key": "无法解锁 SSH 私钥，请检查文件和口令",
  "Local crypto unavailable. Use the installed CLI.":
    "本地加密模块不可用，请使用已安装的 CLI。",
  "key envelope cannot be decrypted": "无法解密密钥信封",
  "body authentication failed": "正文完整性验证失败",
  "invalid device confirmation": "设备确认信息无效",
  "{id} · {provenance}": "{id} · {provenance}",
  "{id} · {provenance} · {availability}":
    "{id} · {provenance} · {availability}",
  "signed-device": "设备签名",
  "unsigned-account": "账号上传（无设备签名）",
  "{view} · KyrinBox": "{view} · KyrinBox",
};
