import { requestOptions, serverApi } from "../../../lib/api";
import { parsePhotoPath } from "../../../lib/photos";
import { reportError } from "../../../lib/report-error";

const notFound = () =>
  new Response("Not found", {
    status: 404,
    headers: { "Cache-Control": "no-store" },
  });

/**
 * Отдаёт фотографию товара, логотип, баннер или фото категории из локального хранилища Go API (ADR-008): браузер
 * к API не обращается. В production FILES_PUBLIC_URL ведёт прямо в хранилище.
 * Фотографии публичны, поэтому сессия не проверяется.
 */
export async function GET(
  _request: Request,
  { params }: { params: Promise<{ path: string[] }> },
) {
  const path = parsePhotoPath(`/files/${(await params).path.join("/")}`);
  if (!path) return notFound();
  try {
    const { storeId, productId, folder, imageId, file } = path;
    const options = { parseAs: "arrayBuffer", ...requestOptions() } as const;
    const own = { params: { path: { storeId, imageId, file } }, ...options };
    const api = serverApi();
    const { data, response } = productId
      ? await api.GET("/files/stores/{storeId}/products/{productId}/{imageId}/{file}", {
          params: { path: { storeId, productId, imageId, file } },
          ...options,
        })
      : folder === "banners"
        ? await api.GET("/files/stores/{storeId}/banners/{imageId}/{file}", own)
        : folder === "categories"
          ? await api.GET("/files/stores/{storeId}/categories/{imageId}/{file}", own)
          : await api.GET("/files/stores/{storeId}/logo/{imageId}/{file}", own);
    if (response.status === 404) return notFound();
    if (!data) throw new Error(`HTTP ${response.status}`);
    return new Response(data as ArrayBuffer, {
      headers: {
        "Content-Type": file === "share.jpg" ? "image/jpeg" : "image/webp",
        "X-Content-Type-Options": "nosniff",
        // Файл по этому адресу не меняется: новая фотография - новый ID.
        "Cache-Control": "public, max-age=31536000, immutable",
      },
    });
  } catch (error) {
    reportError("Get photo", error);
    return new Response("Unavailable", {
      status: 502,
      headers: { "Cache-Control": "no-store" },
    });
  }
}
