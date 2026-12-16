// Деплой на сервер (ADR-011): npm run deploy [-- <коммит>].
// Без коммита - текущий. Прежний коммит - откат. Адрес сервера - DEPLOY_HOST в .env.
import { execFileSync, spawn } from "node:child_process";

const ROOT = "/opt/online-market";
const host = process.env.DEPLOY_HOST;
if (!host || host.startsWith("-")) fail("Укажите DEPLOY_HOST в .env, например root@203.0.113.10.");

const [commit = "HEAD", ...rest] = process.argv.slice(2);
if (rest.length > 0 || commit.startsWith("-")) fail("Использование: npm run deploy [-- <коммит>]");

let version;
try {
  version = git("rev-parse", "--verify", "--quiet", `${commit}^{commit}`);
} catch {
  fail(`Коммита ${commit} нет в этом репозитории.`);
}
if (commit === "HEAD" && git("status", "--porcelain")) {
  console.warn("Есть незакоммиченные изменения: в деплой они не попадут.");
}
console.log(`Версия ${version}: ${git("log", "-1", "--format=%s", version)}`);

// Настройки сервера берутся из того же коммита, что и образы.
const archive = spawn("git", ["archive", "--format=tar", version, "infra"], {
  stdio: ["ignore", "pipe", "inherit"],
});
const unpack = `set -e; cd ${ROOT}; rm -rf infra.new unpack.tmp; mkdir unpack.tmp; tar -x -C unpack.tmp; mv unpack.tmp/infra infra.new; rm -r unpack.tmp; exec sh infra.new/production/deploy.sh ${version}`;
const ssh = spawn("ssh", ["-o", "ServerAliveInterval=15", host, unpack], {
  stdio: ["pipe", "inherit", "inherit"],
});
ssh.on("error", (error) => fail(`ssh: ${error.message}`));
ssh.stdin.on("error", () => {}); // причину напишет сам ssh
archive.stdout.pipe(ssh.stdin);
ssh.on("close", (code) => {
  if (code) fail("Деплой не выполнен.");
});

function git(...args) {
  return execFileSync("git", args, { encoding: "utf8" }).trim();
}

function fail(message) {
  console.error(message);
  process.exit(1);
}
