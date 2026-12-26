# 02: Proje iskeleti tek komutla açılır

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §2, §8, §12; D15, D31, D32, D34, D37, D38, D41, D56, D57, D58, D60, D61, D62

## Ne yapılacak

`docker compose up` bütün servisleri açar. Tarayıcıda çalışma modunu gösteren boş bir sayfa görünür. `make test` çalışır ve arkasında container bırakmaz.

## Önce bitmesi gerekenler

- [22: Arayüz testleri tarayıcısız çalışır](22-web-testleri-jsdom.md)

## Dikkat

- Katmanlar [design/backend.md](../design/backend.md) düzenine göre, yalnızca iskelet olarak kurulur; iş kuralı içermez.
- Ekranın backend'den beklediği bütün işler, ticket numaralarıyla: [backend-notes.md](../design/backend-notes.md).
- `web/` hazırdır. `make test`, `web/Dockerfile` içindeki `test` hedefini de çalıştırır.

## Kabul kriterleri

- [ ] Temiz kopyada tek komutla bütün servisler sağlıklı duruma gelir
- [ ] `api` ve iki `worker` aynı anda açılınca migration bir kez çalışır
- [ ] `/livez` DB kapalıyken 200, `/readyz` DB kapalıyken 503 döner
- [ ] Postgres 18 kullanılır; River `river`, uygulama tabloları `public` şemasındadır; örnek bir iş, transaction geri alınınca çalışmaz, kaydedilince çalışır
- [ ] Valkey `kill -9` sonrası açılınca 1 saniyeden eski veriyi korur
- [ ] Valkey kapalıyken `/readyz` 200 döner ve servisler çalışmaya devam eder
- [ ] Servisler Valkey kapalıyken de açılır, Valkey gelince yeniden başlatılmadan bağlanır
- [ ] Hatalı değer veya bilinmeyen `SCC_*` adı açılışı durdurur, bütün hatalar birlikte yazılır; boş değer varsayılanı kullanır
- [ ] `AI_API_KEY` yalnızca `worker` container'ında bulunur; `Secret` tipi zap, `fmt` ve JSON çıktısında görünmez
- [ ] Bilinmeyen yol, fazla büyük gövde, beklenmeyen hata ve panic `{"code"}` gövdesiyle döner; iç hata metni yanıtta yoktur, 500 `trace_id` taşır
- [ ] `http://localhost` ve `http://127.0.0.1` adreslerinden yollanan istek kabul edilir, başka `Origin` 403 alır
- [ ] `obs.Start` ile açılan span'in ortak alanları alt span'lerde ve logda birer kez görünür; log `trace_id` ve `span_id` taşır (D61)
- [ ] nginx `/events` yolunda tamponlama yapmaz ve 15 saniyelik `ping` arasında bağlantıyı kapatmaz; `/campaigns/:id` yenilenince sayfa açılır, 404 dönmez
- [ ] İstemci IP'si span'lere yazılmaz
- [ ] SIGTERM alan servis süresi içinde kapanır, süren River işi biter
- [ ] `make lint` sabit sürümlü `golangci-lint` imajıyla Go 1.27 kodunda çalışır
- [ ] `AI_API_KEY` yokken sayfada test modu, varken canlı mod rozeti görünür; key hiçbir yanıtta yer almaz
- [ ] `make test` yalnızca Docker kurulu makinede çalışır; `-race` açıktır (D62)
- [ ] `make test-e2e` ayrı bir compose projesinde `api`'ye ulaşır, sonra container, ağ ve volume bırakmaz; `make test` onu çalıştırmaz
- [ ] Aynı anda koşan iki test birbirinin satırını görmez
- [ ] `make test` sonrasında, testler yarıda kesilse bile, testin açtığı container, ağ ve volume kalmaz
- [ ] `make test`, izin verilmeyen bir katman import'u eklenince başarısız olur (D38)
- [ ] `.env` git'e girmez, `.env.example` bütün ayarları açıklar
