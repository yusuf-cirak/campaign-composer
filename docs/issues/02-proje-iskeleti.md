# 02: Proje iskeleti tek komutla açılır

Status: done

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

- [x] Temiz kopyada tek komutla bütün servisler sağlıklı duruma gelir
  - `docker compose up -d --build --wait`: 8 container `healthy`, volume'lar boşken (27 Aralık 2026)
- [x] `api` ve iki `worker` aynı anda açılınca migration bir kez çalışır
  - `TestMigrate_ConcurrentStartsRunItOnce`
- [x] `/livez` DB kapalıyken 200, `/readyz` DB kapalıyken 503 döner
  - `TestOpen_SurvivesValkeyAndReportsPostgres`
- [x] Postgres 18 kullanılır; River `river`, uygulama tabloları `public` şemasındadır; örnek bir iş, transaction geri alınınca çalışmaz, kaydedilince çalışır
  - `TestMigrate_ConcurrentStartsRunItOnce`, `TestJobs_FollowTheTransaction`
- [x] Valkey `kill -9` sonrası açılınca 1 saniyeden eski veriyi korur
  - `TestValkey_KeepsDataAfterKill`
- [x] Valkey kapalıyken `/readyz` 200 döner ve servisler çalışmaya devam eder
  - `TestOpen_SurvivesValkeyAndReportsPostgres`; compose'da Valkey durdurulunca `api` ve `worker` 200 döndü
- [x] Servisler Valkey kapalıyken de açılır, Valkey gelince yeniden başlatılmadan bağlanır
  - `TestOpen_SurvivesValkeyAndReportsPostgres`
- [x] Hatalı değer veya bilinmeyen `SCC_*` adı açılışı durdurur, bütün hatalar birlikte yazılır; boş değer varsayılanı kullanır
  - `config_test.go`: `ReportsEveryProblemAtOnce`, `EmptyValueKeepsDefault`, `RejectsWorkerSettings`
- [x] `AI_API_KEY` yalnızca `worker` container'ında bulunur; `Secret` tipi zap, `fmt` ve JSON çıktısında görünmez
  - `docker compose config` çıktısı; `config_test.go`: `Secret_NeverPrints`
- [x] Bilinmeyen yol, fazla büyük gövde, beklenmeyen hata ve panic `{"code"}` gövdesiyle döner; iç hata metni yanıtta yoktur, 500 `trace_id` taşır
  - `TestErrors_AlwaysHaveACodeAndNeverDetails`
- [x] `http://localhost` ve `http://127.0.0.1` adreslerinden yollanan istek kabul edilir, başka `Origin` 403 alır
  - `TestOrigin_OnlyOwnPagesMayWrite`
- [x] `obs.Start` ile açılan span'in ortak alanları alt span'lerde ve logda birer kez görünür; log `trace_id` ve `span_id` taşır (D61)
  - `telemetry_test.go`: `Start_FieldsReachChildSpansAndLogsOnce`
- [x] nginx `/events` yolunda tamponlama yapmaz ve 15 saniyelik `ping` arasında bağlantıyı kapatmaz; `/campaigns/:id` yenilenince sayfa açılır, 404 dönmez
  - `TestWeb_LiveStreamPassesThroughNginx`
- [x] İstemci IP'si span'lere yazılmaz
  - `TestErrors_AlwaysHaveACodeAndNeverDetails`
- [x] SIGTERM alan servis süresi içinde kapanır, süren River işi biter
  - `TestProcess_SIGTERMStopsCleanly`, `TestRun_FinishesTheRunningJobBeforeStopping`
- [x] `make lint` sabit sürümlü `golangci-lint` imajıyla Go 1.27 kodunda çalışır
  - `make lint`: `0 issues`, imaj `golangci-lint:v2.16.0`
- [x] `AI_API_KEY` yokken sayfada test modu, varken canlı mod rozeti görünür; key hiçbir yanıtta yer almaz
  - `TestMeta_TellsTheModeAndGivesAnIdentity`; key `api` container'ına hiç gitmez
- [x] `make test` yalnızca Docker kurulu makinede çalışır; `-race` açıktır (D62)
  - `make test`, `golang:1.27` container'ında `go test -race`
- [x] `make test-e2e` ayrı bir compose projesinde `api`'ye ulaşır, sonra container, ağ ve volume bırakmaz; `make test-go` onu çalıştırmaz
  - `make test-e2e` sonrasında e2e adlı container, ağ ve volume kalmadı; `make test-go` içinde `TestWeb_ReachesAPIAndServesPages` atlanır
- [x] Aynı anda koşan iki test birbirinin satırını görmez
  - `TestNewDB_TestsDoNotSeeEachOther`
- [x] `make test` sonrasında, testler yarıda kesilse bile, testin açtığı container, ağ ve volume kalmaz
  - Test container'ı `docker kill` ile öldürüldü, açtığı 6 container 13 saniyede silindi
- [x] `make test`, izin verilmeyen bir katman import'u eklenince başarısız olur (D38)
  - `TestArchitecture_ImportsFollowTheLayers`, `TestArchitecture_RuleCatchesForbiddenImports`
- [x] `.env` git'e girmez, `.env.example` bütün ayarları açıklar
  - `.gitignore`, `.env.example`

## Comments

- **nginx kriteri** SSE yolu 05'te yazılınca kanıtlanır, 02 o zaman kapanır.
- **Go imajı:** Linter v2.8.0 Go 1.27'yi açamadı, v2.16.0 kullanılıyor.
