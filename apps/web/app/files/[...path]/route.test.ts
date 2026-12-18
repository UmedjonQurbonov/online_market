import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { startApi, stopApi, TEST_INTERNAL_KEY } from "../../../lib/test-api";
import { GET } from "./route";

const ID = "01a277fc-3db1-7d6e-b0ec-1c5b62ba5cce";
const PATH = `stores/${ID}/products/${ID}/${ID}/card.webp`;

beforeEach(() => {
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(async () => {
  await stopApi();
  vi.restoreAllMocks();
});

function visit(path: string) {
  return GET(new Request("http://app.market.test/files/x"), {
    params: Promise.resolve({ path: path.split("/") }),
  });
}

const LOGO = `stores/${ID}/logo/${ID}/card.webp`;
const BANNER = `stores/${ID}/banners/${ID}/full.webp`;
const CATEGORY = `stores/${ID}/categories/${ID}/card.webp`;

test.each([PATH, LOGO, BANNER, CATEGORY])("отдаёт файл из Go API без изменений: %s", async (path) => {
  const file = Buffer.from([0x52, 0x49, 0x46, 0x46, 0x00, 0xff, 0x80]);
  const requests: string[] = [];
  await startApi((request, response) => {
    requests.push(`${request.url} ${request.headers["x-internal-key"]}`);
    response.writeHead(200, { "Content-Type": "image/webp" });
    response.end(file);
  });
  const response = await visit(path);
  expect(response.status).toBe(200);
  expect(Buffer.from(await response.arrayBuffer()).equals(file)).toBe(true);
  expect(Object.fromEntries(response.headers)).toEqual({
    "cache-control": "public, max-age=31536000, immutable",
    "content-type": "image/webp",
    "x-content-type-options": "nosniff",
  });
  expect(requests).toEqual([`/files/${path} ${TEST_INTERNAL_KEY}`]);
});

test("картинка для мессенджеров - JPEG", async () => {
  await startApi((_request, response) => {
    response.writeHead(200, { "Content-Type": "image/jpeg" });
    response.end("x");
  });
  const response = await visit(PATH.replace("card.webp", "share.jpg"));
  expect(response.headers.get("content-type")).toBe("image/jpeg");
});

test.each([
  [404, 404],
  [500, 502],
  [401, 502],
])("ответ API %i превращается в %i и не кешируется", async (from, to) => {
  await startApi((_request, response) => {
    response.writeHead(from, { "Content-Type": "application/json" });
    response.end('{"code":"secret_details"}');
  });
  const response = await visit(PATH);
  expect(response.status).toBe(to);
  expect(response.headers.get("cache-control")).toBe("no-store");
  expect(await response.text()).not.toContain("secret_details");
});

test("чужой адрес до API не доходит", async () => {
  let requests = 0;
  await startApi((_request, response) => {
    requests++;
    response.end();
  });
  for (const path of [
    "../admin/stores",
    `stores/${ID}/products/${ID}/${ID}/original.webp`,
    `stores/${ID}/products/${ID}/../card.webp`,
    `${PATH}/more`,
    `stores/${ID}/logo/card.webp`,
    `stores/${ID}/logo/${ID}/${ID}/card.webp`,
    `stores/${ID}/banner/${ID}/card.webp`,
    `stores/${ID}/categories/${ID}/${ID}/card.webp`,
  ]) {
    expect((await visit(path)).status).toBe(404);
  }
  expect(requests).toBe(0);
});
