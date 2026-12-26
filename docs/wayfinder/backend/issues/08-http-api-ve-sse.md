# HTTP API ve SSE sözleşmesi

Type: grilling
Status: open
Blocked by: 03, 07

## Question

API sözleşmesi ekranların ihtiyacını ve domain modelini birlikte nasıl karşılar?

- Bütün yollar: istek, yanıt, durum kodları, hata kodları, `Idempotency-Key` ve `version`.
- `GET /api/campaigns/:id` yanıtının yeniden modellenmesi; `docs/design/backend-notes.md` maddeleri korunur.
- SSE: `state`, `draft`, `draft_reset`, `ping`; ilk durum, kaldığı yerden devam ve paylaşılan saniyelik okuma.
- Sözleşme nerede durur: spec mi, OpenAPI mı? Frontend ile uyumu ne denetler?
- Frontend'de değişecekler ayrı bir listede toplanır.

"River, Fiber ve loglama araçlarının doğrulanması" araştırmasından gelenler:

- İstek timeout'u SSE yoluna uygulanmaz; araya giren iptal edilebilir context akışı açılır açılmaz kapatır.
- Okumayan istemci yazmayı bekletir; `WriteTimeout` varsayılan olarak kapalıdır ve ayarlanmalıdır.
- Kapanırken açık akışlar `stream.Context()` ile biter; ekran yeniden bağlanır.
