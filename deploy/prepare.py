#!/usr/bin/env python3
"""Build a disposable source tree from tracked files without editing upstream."""
import json
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
DEPLOY = ROOT / "deploy"
OUTPUT = ROOT / "build/self-host-src"
MARKER = ".generated-by-sharkode-prepare"


def domain(value):
    if not isinstance(value, str) or len(value) > 253 or "." not in value or not all(
        re.fullmatch(r"[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?", label)
        for label in value.split(".")
    ):
        raise SystemExit("请填写纯域名，不含协议、端口或路径")
    return value.lower()


def generate(tree, host, port, ddns, stun_port):
    files = subprocess.check_output(["git", "ls-files", "-z"], cwd=ROOT).decode().split("\0")
    for name in files:
        if not name or name.split("/")[0] in ("deploy", "build", ".github", "docs"):
            continue
        src = ROOT / name
        if src.is_file():
            (tree / name).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(src, tree / name)
    for name in ("deploy/Dockerfile", "deploy/Dockerfile.dockerignore",
                 "deploy/init-admin.py"):
        (tree / name).parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ROOT / name, tree / name)
    shutil.copytree(DEPLOY / "overlay", tree, dirs_exist_ok=True)
    subprocess.run(["git", "apply", "--directory=" + str(tree.relative_to(ROOT)),
                    "deploy/ddns.patch"], cwd=ROOT, check=True)

    def change(name, old, new, count=1):
        path = tree / name
        data = path.read_text()
        if data.count(old) != count:
            raise SystemExit(f"上游结构已变化，检查 {name} 中的 {old!r}。保留上一份生成结果。")
        path.write_text(data.replace(old, new))

    address = f"{host}:{port}"
    change("Shared/Protocol.swift", 'static let activeHost = "gateway.example.invalid"',
           f'''static let activeHost = "{host}"
    static let port: UInt16 = {port}
    static let authority = activeHost + ":" + String(port)
    static let stunURI = "stun:{ddns}:{stun_port}"''')
    change("Shared/Protocol.swift", "if port == 443 &&", "if port == Self.port &&")
    for name in ["Mac/Host.swift", "Mac/MacApp.swift"]:
        change(name, "account?.port ?? 443", "account?.port ?? SharkodeService.port")
    for name in ["Phone/AccountEntry.swift", "Phone/AppleLogin.swift"]:
        change(name, "port:443", "port:SharkodeService.port", 2 if "Entry" in name else 1)
    change("Phone/AccountEntry.swift", "authenticate(server: account.host,",
           "authenticate(server: SharkodeService.authority,")
    change("Shared/PeerPreview.swift", 'let stun="stun:"+server+":443"',
           "let stun = SharkodeService.stunURI", 2)
    for name in ["Shared/InterfaceLanguage.swift", "Phone/PhoneApp.swift"]:
        change(name, 'SharkodeService.activeHost+"/v1', 'SharkodeService.authority+"/v1')
    for name in ["Phone/ReviewLinks.swift", "Phone/PhoneModel.swift", "Mac/Pilot/CloudSpeech.swift"]:
        change(name, ".port == 443", ".port == SharkodeService.port")
    for name in ["Phone/ReviewLinks.swift", "Phone/PairView.swift", "Shared/InterfaceLanguage.swift",
                 "Mac/Pilot/CloudSpeech.swift", "Phone/DirectAddressSettings.swift",
                 "project.yml", "Mac/Info.plist"]:
        change(name, "gateway.example.invalid", address, 2 if "PairView" in name else 1)
    change("Cloud/smtp.go", "@MAIL_SITE@", address)
    change("Cloud/newsletter.go", "https://legacy.example.invalid", "https://" + address)
    change("Cloud/email_test.go", 'approve.Host != "legacy.example.invalid"', f'approve.Host != "{address}"')
    change("Cloud/mail_delivery.go", 'return g.mailer != nil || os.Getenv("SHARKODE_MAIL_READY") == "1"',
           'return g.mailer != nil || smtpReady() || os.Getenv("SHARKODE_MAIL_READY") == "1"')
    change("Cloud/mail_delivery.go", "return submitLetter(m)",
           'if os.Getenv("SMTP_HOST") != "" { return sendSMTP(m) }\n\treturn submitLetter(m)')
    change("Cloud/main.go", 'Addr: "127.0.0.1:48700"', 'Addr: "0.0.0.0:48700"')
    change("Cloud/admin.go", 'net.Listen("tcp", "127.0.0.1:48701")', 'net.Listen("tcp4", "0.0.0.0:48701")')
    change("Cloud/slb.go", "@ADMIN_HOST@", host)
    change("Cloud/main.go", "return server.ListenAndServe()", "return serveCloud(&server)")
    change("Cloud/admin.go", "Handler: g.adminSession(auth)", "Handler: localConsole(g.adminSession(auth))")
    # Keep identical logging settings in the two independent Go modules.
    shutil.copy2(tree / "Peer/cmd/stun/logging.go", tree / "Cloud/logging.go")
    change("Cloud/main.go", "func main() {", 'func main() {\n\tconfigureLogs("cloud")')
    change("Cloud/main.go", "log.Fatal(err)", 'serviceEvent(logError, "cloud stopped", "error", err); os.Exit(1)')
    change("Cloud/admin.go", "go server.Serve(ln)", "go serveAdmin(server, ln)")
    for name in ("Cloud/email_access.go", "Cloud/email_accounts.go"):
        change(name, '!g.codeMailReady() {',
               '!g.codeMailReady() {\n\t\tserviceEvent(logError, "mail unavailable", "stage", "config")',
               2 if name.endswith("access.go") else 1)
    sandbox_guard = 'if (op == "sandbox-status" || op == "sandbox-lifetime-checkout") && (g.sandboxBiz == nil || g.sandboxBiz == g.biz) {'
    change("Cloud/commerce.go", sandbox_guard, sandbox_guard +
           '\n\t\tserviceEvent(logError, "沙盒账本未初始化，请检查 SHARKODE_SANDBOX_BILLING", "op", op)')
    change("Cloud/speech_live.go", 'if key == "" || !strings.HasPrefix(ws, "ws-") || strings.Trim(ws, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {',
           'if key == "" || !validWorkspaceID(ws) {')
    change("Cloud/speech.go", 'if !strings.HasPrefix(workspace, "ws-") || strings.Trim(workspace, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {',
           'if !validWorkspaceID(workspace) {')
    change("Cloud/speech_live.go", 'w.WriteHeader(503)',
           'serviceEvent(logError, "实时语音配置缺失或无效，请检查百炼密钥与业务空间 ID")\n\t\tw.WriteHeader(503)')
    stun = "Peer/cmd/stun/main.go"
    change(stun, '"log"', '"log/slog"')
    change(stun, "log.Fatal(", "stunFatal(", 3)
    change(stun, "func main() {", 'func stunFatal(err error) { slog.Error("stun stopped", "error", err); os.Exit(1) }\nfunc main() {')
    change(stun, "func main() {", 'func main() {\n\tconfigureLogs("stun")')
    change(stun, 'log.Printf("IPv6 STUN unavailable: %v", err)', 'serviceEvent(logWarn,"IPv6 unavailable","error",err)')
    change(stun, "func serve(c *net.UDPConn) {", 'func serve(c *net.UDPConn) {\n\tserviceEvent(logInfo,"listening","addr",c.LocalAddr().String())')
    change(stun, "total = 0", 'serviceEvent(logDebug,"stun interval","responses",total)\n\t\ttotal = 0')
    change("Relay/Dockerfile", "COPY node.py /node.py", "COPY node.py service_log.py /")
    relay = "Relay/node.py"
    change(relay, "import http.client", "import http.client\nfrom service_log import event")
    change(relay, "    child = subprocess.Popen", '    event("info", "starting turnserver", port=3478)\n    child = subprocess.Popen')
    change(relay, "raise SystemExit(child.wait(timeout=60))",
           'status = child.wait(timeout=60)\n            event("error", "turnserver exited", status=status)\n            raise SystemExit(status)')
    change(relay, 'print("DDNS 解析失败，暂时保留当前地址。", flush=True)', 'event("warn", "DDNS lookup failed, keeping previous address")')
    change(relay, 'print("公网地址已变更，重新启动 TURN。", flush=True)', 'event("info", "public address changed, restarting TURN")')
    change(relay, "            changed = sync_address()", '            changed = sync_address()\n            event("debug", "DDNS checked", changed=changed)')
    change(relay, 'raise SystemExit("请先运行 Sharkode 节点安装命令。")',
           'event("error", "relay not initialized, run setup")\n            raise SystemExit(1)')
    change(relay, 'except (OSError, http.client.HTTPException, ValueError, KeyError):',
           'except (OSError, http.client.HTTPException, ValueError, KeyError) as exc:\n        event("error", "relay operation failed", error_type=type(exc).__name__)')
    # Bake public endpoint defaults into the images, never server credentials.
    with (tree / "deploy/Dockerfile").open("a") as core:
        core.write(f"\nENV SHARKODE_STUN_ADDR=:{stun_port}\n")
    with (tree / "Relay/Dockerfile").open("a") as relay:
        relay.write(f"\nENV SHARKODE_RELAY_DDNS={ddns}\n")
    (tree / MARKER).write_text(address + "\n")


def main():
    cfg = json.loads((DEPLOY / "endpoint.json").read_text())
    host = domain(cfg["host"])
    ddns = domain(cfg.get("ddns", host))
    port = cfg["port"]
    stun_port = cfg.get("stun_port", port)
    if any(type(n) is not int or not 80 <= n <= 65535 for n in (port, stun_port)):
        raise SystemExit("端口须为 80–65535 的整数")
    OUTPUT.parent.mkdir(exist_ok=True)
    if OUTPUT.is_symlink() or (OUTPUT.exists() and not (OUTPUT / MARKER).is_file()):
        raise SystemExit(f"拒绝覆盖非生成目录 {OUTPUT}")
    with tempfile.TemporaryDirectory(dir=OUTPUT.parent) as temp:
        tree = Path(temp) / "src"
        generate(tree, host, port, ddns, stun_port)
        previous = Path(temp) / "previous"
        if OUTPUT.exists():
            OUTPUT.rename(previous)
        try:
            tree.rename(OUTPUT)
        except OSError:
            if previous.exists():
                previous.rename(OUTPUT)
            raise
    print(f"已生成 {OUTPUT}，HTTPS {host}:{port}，STUN {ddns}:{stun_port}")


if __name__ == "__main__":
    main()
