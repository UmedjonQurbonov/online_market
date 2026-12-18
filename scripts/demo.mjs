// Показ сайта с этого компьютера через бесплатные адреса Cloudflare (docs/demo.md):
// npm run demo -- <slug> [<slug>...]
// Админка и каждый магазин получают свой адрес *.trycloudflare.com. После
// перезапуска адреса меняются. Компьютер не засыпает, пока команда работает.
import { execFileSync, spawn } from "node:child_process";
import { existsSync } from "node:fs";
import http from "node:http";
import net from "node:net";
import path from "node:path";

const WEB_PORT = Number(process.env.DEMO_PORT || 3100);
const API_ADDR = process.env.API_ADDR || "127.0.0.1:8090";
const WINDOWS = process.platform === "win32";
// Сайт слушает только этот компьютер. Именно localhost: по этому имени Next.js
// передаёт запрос сам себе после proxy.ts.

const args = process.argv.slice(2);
const build = !args.includes("--no-build");
const slugs = args.filter((arg) => arg !== "--no-build");
if (
  slugs.length === 0 ||
  slugs.some((slug) => !/^[a-z0-9-]+$/.test(slug) || slug === "app")
) {
  fail(
    "Использование: npm run demo -- <адрес магазина> [<адрес магазина>...] [--no-build]\nНапример: npm run demo -- sport-health test-shop",
  );
}
const cloudflared = findCloudflared();

const children = [];
let stopping = false;
process.on("SIGINT", () => stop(0));
process.on("SIGTERM", () => stop(0));

for (const [name, address] of [
  ["сайт", `localhost:${WEB_PORT}`],
  ["API", API_ADDR],
]) {
  if (await busy(address)) {
    fail(
      `Порт ${address} (${name}) занят. Остановите npm run dev или задайте другой DEMO_PORT.`,
    );
  }
}

if (build) {
  console.log("Сборка API и сайта, это займёт пару минут...");
  run("npm", ["run", "build:api"]);
  run("npm", ["run", "build:web"]);
}

console.log("Открываю адреса Cloudflare...");
const sites = ["app", ...slugs];
const hosts = await Promise.all(sites.map(tunnel));
const admin = hosts[0];
const siteHosts = sites.map((site, i) => `${hosts[i]}=${site}`).join(",");

const api = path.join("services", "api", "bin", WINDOWS ? "api.exe" : "api");
if (!existsSync(api)) fail("API не собран: запустите без --no-build.");
start("api", path.resolve(api), [], {
  cwd: path.join("services", "api"),
  env: { ...process.env, ADMIN_URL: `https://${admin}` },
});
start(
  "web",
  "npx",
  ["next", "start", "-p", String(WEB_PORT), "-H", "localhost"],
  {
    cwd: path.join("apps", "web"),
    env: { ...process.env, SITE_HOSTS: siteHosts, DEMO: "1" },
  },
);
keepAwake();

await waitFor(`http://localhost:${WEB_PORT}/login`, admin);
console.log("\nСайт открыт. Адреса (после перезапуска будут другими):");
console.log(`  Кабинет:   https://${admin}`);
slugs.forEach((slug, i) => console.log(`  ${slug}: https://${hosts[i + 1]}`));
console.log("\nОстановить: Ctrl+C. Компьютер не уснёт, пока команда работает.");

/** Запускает туннель и ждёт его адрес. */
function tunnel(site) {
  return new Promise((resolve, reject) => {
    const child = start(
      `tunnel ${site}`,
      cloudflared,
      ["tunnel", "--no-autoupdate", "--url", `http://localhost:${WEB_PORT}`],
      { quiet: true },
    );
    const timer = setTimeout(
      () => reject(new Error("Cloudflare не дал адрес за минуту")),
      60_000,
    );
    let log = "";
    child.stderr.on("data", (chunk) => {
      log += chunk;
      const found = /https:\/\/([a-z0-9-]+\.trycloudflare\.com)/.exec(log);
      if (found) {
        clearTimeout(timer);
        resolve(found[1]);
      }
    });
  }).catch((error) => fail(`${site}: ${error.message}`));
}

/** Ждёт, пока сайт ответит, затем проверяет адрес снаружи. */
async function waitFor(url, host) {
  for (let i = 0; i < 120; i++) {
    const status = await new Promise((resolve) => {
      const request = http.get(
        url,
        { headers: { host, "x-forwarded-for": "127.0.0.1" } },
        (response) => {
          response.resume();
          resolve(response.statusCode);
        },
      );
      request.on("error", () => resolve(0));
    });
    if (status && status < 500) break;
    await sleep(1000);
  }
  // Новый адрес Cloudflare начинает работать не сразу.
  for (let i = 0; i < 30; i++) {
    try {
      if ((await fetch(`https://${host}/login`)).ok) return;
    } catch {}
    await sleep(2000);
  }
  console.warn(
    "Адрес кабинета пока не открывается снаружи. Подождите минуту и попробуйте ещё раз.",
  );
}

function start(name, command, commandArgs, { quiet = false, ...options } = {}) {
  const child = spawn(command, commandArgs, {
    ...options,
    shell: WINDOWS && !path.isAbsolute(command),
    stdio: ["ignore", quiet ? "ignore" : "inherit", quiet ? "pipe" : "inherit"],
  });
  child.on("exit", (code) => {
    if (!stopping) {
      console.error(`${name} остановился (код ${code}). Останавливаю всё.`);
      stop(1);
    }
  });
  children.push(child);
  return child;
}

/** Не даёт Windows уснуть, пока процесс жив. Настройки питания не меняет. */
function keepAwake() {
  if (!WINDOWS) return;
  const script =
    "$s = Add-Type -PassThru -Name P -Namespace W -MemberDefinition '[DllImport(\"kernel32.dll\")] public static extern uint SetThreadExecutionState(uint f);';" +
    "while ($true) { [void]$s::SetThreadExecutionState(0x80000001); Start-Sleep 30 }";
  start("keep-awake", "powershell", ["-NoProfile", "-Command", script], {
    quiet: true,
  }).stderr.resume();
}

function stop(code) {
  if (stopping) return;
  stopping = true;
  for (const child of children) {
    if (child.exitCode !== null || !child.pid) continue;
    try {
      if (WINDOWS)
        execFileSync("taskkill", ["/PID", String(child.pid), "/T", "/F"], {
          stdio: "ignore",
        });
      else child.kill();
    } catch {}
  }
  process.exit(code);
}

function busy(address) {
  const [host, port] = address.split(/:(?=\d+$)/);
  return new Promise((resolve) => {
    const socket = net.connect(Number(port), host);
    socket.once("connect", () => (socket.destroy(), resolve(true)));
    socket.once("error", () => resolve(false));
  });
}

function findCloudflared() {
  if (process.env.CLOUDFLARED) return process.env.CLOUDFLARED;
  for (const file of [
    "C:\\Program Files (x86)\\cloudflared\\cloudflared.exe",
    "C:\\Program Files\\cloudflared\\cloudflared.exe",
  ]) {
    if (WINDOWS && existsSync(file)) return file;
  }
  try {
    execFileSync(WINDOWS ? "where" : "which", ["cloudflared"], {
      stdio: "ignore",
    });
    return "cloudflared";
  } catch {
    fail(
      "Нет cloudflared: установите его (winget install Cloudflare.cloudflared) или укажите путь в CLOUDFLARED.",
    );
  }
}

function run(command, commandArgs) {
  try {
    execFileSync(command, commandArgs, { stdio: "inherit", shell: WINDOWS });
  } catch {
    fail(`Не удалось выполнить: ${command} ${commandArgs.join(" ")}`);
  }
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function fail(message) {
  console.error(message);
  if (children.length) stop(1);
  process.exit(1);
}
