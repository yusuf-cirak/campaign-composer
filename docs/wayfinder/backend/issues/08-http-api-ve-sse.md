# HTTP API ve SSE sözleşmesi

Type: grilling
Status: resolved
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

## Answer

Kararlar: D60 (yeni), D23, D27 ve D40 (değişti). Elenen seçenekler ve dayanaklar: [ADR 0033](../../../adr/0033-http-api-sozlesmesi.md). Alanlar ve kodlar: [spec §8](../../../spec.md); key ve çalıştırma kuralları: [spec §5](../../../spec.md).

- **Kaynak:** Spec. OpenAPI yok; iki taraf aynı örnek dosyaları okur.
- **Tekrar:** Aynı key güncel durumu döner. **Tekrar dene** ekranda görülen çalıştırma numarasını taşır.
- **SSE:** Devam noktası üretimi, çalıştırmayı ve kaydı birlikte taşır. Postgres 10 saniye okunamazsa akış kapanır.
- **Sınırlar:** 2.000 ve 500 karakter, 64 KB, 50 kampanya, kimlik başına 20 akış.
- **Bulunan hata:** `runs` sıfırlandığı için **Tekrar dene**, Valkey'deki eski bozuk yanıtı yeniden okurdu.
- **Ekranda değişecekler:** [backend-notes.md](../../../design/backend-notes.md).
- **Denenmedi:** Fiber'ın SSE yazma süresi kaynak koddan okundu; test [14: Gönderimi canlı izleme](../../../issues/14-canli-takip.md) içindedir.
