# Backend: kod düzeni

Karar: [DECISIONS.md](../../DECISIONS.md) D38, D54, D55, D56, D57, D58, D59, D60, D61, D62, D64. Elenen seçenekler: [ADR 0012](../adr/0012-modular-monolith.md), [ADR 0027](../adr/0027-domain-modeli.md), [ADR 0028](../adr/0028-kilit-sirasi.md), [ADR 0029](../adr/0029-postgres-semasi.md), [ADR 0030](../adr/0030-kutuphaneler-ve-kurulum.md), [ADR 0031](../adr/0031-hata-yonetimi.md), [ADR 0032](../adr/0032-provider-sozlesmesi.md), [ADR 0033](../adr/0033-http-api-sozlesmesi.md), [ADR 0034](../adr/0034-gozlemlenebilirlik.md), [ADR 0035](../adr/0035-test-yaklasimi.md), [ADR 0036](../adr/0036-senaryo-modu.md). Davranışın tek kaynağı [spec.md](../spec.md)'dir; bu dosya yalnızca kodun nerede durduğunu anlatır.

## Klasörler

Go projesinin tamamı, `go.mod` ve `Dockerfile` dahil, `backend/` altındadır (D38). Aşağıdaki yollar oraya göredir.

```
cmd/{api,worker,mock-provider,runner,gate}/   her biri ayrı program; yalnızca bağlantıları kurar
internal/
  domain/            tek paket, her kavram kendi dosyasında
  application/       use case'ler ve ihtiyaç duydukları interface'ler
    composer/        kampanya oluşturma, talimatla düzeltme, eksik metin, tekrar dene, AI işi
    campaign/        elle düzenleme, kanallar, başlatma, okuma
    delivery/        hazırlama, gönderim, webhook, kontrol, iptal, kapanış, eski kayıtları silme
  infrastructure/    application'daki interface'leri uygular
    postgres/        bütün SQL, tabloya göre dosyalar; migration'lar ve transaction
    river/           iş tipleri, ekleme ve client
    valkey/  llm/  provider/  telemetry/  config/
    bootstrap/       ortak açılış (`Open`) ve süreç yaşam döngüsü (`Run`)
  presentation/      dışarıdan gelen çağrıyı use case'e çevirir
    httpapi/         HTTP API, SSE, webhook girişi
    worker/          River worker'ları
  mockprovider/      sahte SMS ve email servisi
  scenario/          koşu yöneticisi: senaryo ve söz tanımları, koşu dosyası, hüküm, sahte AI, `/api/scenario`
  gate/              Docker kapısı; Docker soketini gören tek paket
  obs/               ortak alanları context'e ekler, span'i hatasıyla kapatır
  retry/             tekrar beklemesi: üstel artış ve rastgele sapma
  contract/testdata/ iki tarafın okuduğu örnek JSON'lar; Go kodu içermez
  test/              süreç testleri, `make eval` örnekleri (D28), `e2e/` ve ortak yardımcılar (`testkit/`)
```

**Bir akış iki use case paketine uyuyorsa:** AI üretimi başlatabilen her istek `composer`'dadır; `acknowledge-unsupported` de oraya girer. Birden çok alana yazan akış, onu başlatan pakette kalır.

**Use case:** Bir metottur ve adı "fiil + nesne"dir. Kendi dosyasında durur, dosya aynı adı taşır: `Preparer.PrepareRecipients`, `prepare_recipients.go` dosyasındadır. Tip, ortak yollar ve store interface'i konu dosyasındadır (`campaign.go`, `service.go`, `results.go`). `delivery`'de iki tür dosya use case değildir: birden çok use case'in kullandığı adımlar (`settle.go`, `apply_results.go`, `recover.go`, `claim_batch.go`, `save_turn.go`) ve uzun raporlama kodu (`report.go`).

`campaign.Reader` okur, `campaign.Service` yalnızca değiştirir. `composer.Service` istek tarafıdır, `composer.Generator` kuyruktaki AI işidir. Klasörler `command` ve `query` diye ayrılmaz.

## Kim neyi import edebilir

| Paket | İzin verilen |
|---|---|
| `retry` | Yalnızca standart kütüphane |
| `domain` | Standart kütüphane (`uuid` dahil), `retry` |
| `obs` | Yalnızca OpenTelemetry ve zap API'si. `domain` dışında her paket onu import edebilir |
| `application/*` | `domain`, `obs`, `retry`; OpenTelemetry ve zap API'si. Birbirini import etmez |
| `infrastructure/*` | `domain`, `application` ve kendi kütüphanesi. Birbirini import etmez; istisnalar `postgres` → `river` ve aşağıdaki `bootstrap`. `river` ayrıca `retry` kullanır |
| `infrastructure/bootstrap` | `telemetry`, `config`, `postgres`, `river`, `valkey`. Onu yalnızca `cmd/*` import eder |
| `presentation/*` | `domain`, `application` ve kendi kütüphanesi. `worker` → `river` (iş tipleri), `httpapi` → `provider` (webhook gövdesi ve imza) |
| `mockprovider` | `telemetry`, `config`. Provider istemcisini import etmez; sözleşme hatası iki tarafta birden gizlenmesin (D59) |
| `scenario` | `domain`, `obs`, `telemetry`, `config` ve `application/composer` (yalnızca hazır yanıtlar). `postgres`, `provider` ve `mockprovider`'ı import etmez: denetleyen, denetlediği kodu kullanmaz. Kendi SQL'ini yazar |
| `gate` | `obs`, `telemetry`, `config`. `scenario` ile aralarındaki sözleşme HTTP'dir |
| `cmd/*`, `test/*` | Hepsi. `test/*` paketlerini yalnızca `_test.go` dosyaları import eder |

`make test` içindeki bir Go testi import'ları bu tabloyla karşılaştırır ve tabloda olmayanı reddeder. Kuralın tek yeri o testtir, linter'da kopyası tutulmaz.

## Domain modeli

| Nesne | Tablo | Koruduğu kural |
|---|---|---|
| `Campaign` | `campaigns` | Düzenleme, başlatma koşulları, üretim kilidi, `version` |
| `Generation` | `ai_calls` | En fazla 2 çalıştırma, tekrar dene |
| `CampaignChannel` | `campaign_channels`, `campaign_stats` | İptal, kapanış ve gönderimlerle birlikte değişen sayaçlar |
| `Delivery` | `deliveries` | Bir mesajın durumu ve tekrar hakkı |
| `SendChain` | `channel_state` | Yeni bekleme eskisini kısaltmaz; sıradaki işin anı |
| `AddressBlock` | `address_blocks` | Not edildi, kapandı, açıldı |
| `Consent` | `customer_consents` | Kayıt yoksa izin yoktur |
| `AIBudget` | `ai_budget` | Ayrılan ve harcanan toplam günlük limiti aşmaz |
| `WebhookEvent` | `webhook_events` | Olay bir kez işlenir |
| `Customer`, `Behavior` | `customers`, `customer_behaviors` | Yalnızca seed yazar |

- Bir test, uygulamanın yazdığı her tablonun bu listede olduğunu denetler.
- `SendChain`, `AddressBlock` ve `AIBudget`'ta son kararı SQL'in verdiği kurallar vardır (D54); model durumu, adları ve sayıları taşır.

- Kural, metin, `brief` ve sayılar `Campaign` içindeki değerlerdir.
- Kampanya, üretim, müşteri, gönderim ve batch ID'leri ayrı Go tipleridir: `type ID[T any] uuid.UUID`, `type CampaignID = ID[campaignTag]`. `String`, `MarshalText` ve `UnmarshalText` bir kez yazılır; bunlar olmazsa JSON'a base64 yazılır.
- `Campaign`, `Generation` ve `CampaignChannel` alanları gizlidir. Durum yalnızca `Launch`, `Cancel(reason)` gibi metotlarla değişir. Satırdan nesneyi kuran fonksiyon, çelişkili satırda hata döner.
- `Delivery` düz değerdir. Yeni durumu saf bir fonksiyon hesaplar; webhook ve kontrol işi aynı fonksiyonu kullanır.
- Sonuç `Skipped(SkipReason)` veya `Failed(FailReason)` ile kurulur; `failed` + `consent_revoked` derlenmez.
- Metin her zaman kurulabilir. `Check(brief)` sorunları döner, `Launch` hata düzeyindekini reddeder.
- **Satırlar `domain`'e yüklenir:** gönderim turu (en fazla 100), webhook (en fazla 1.000), kontrol işi. Tek toplu `UPDATE` ile yazılır.
- **Yalnızca SQL çalışır:** hazırlama, iptalde kalanlar, süresi dolanlar. Yeni durumu `domain` verir (`Ending`), SQL yazar ve kaç kişinin değiştiğini döner; sayaçları ve kapanışı yine `domain` hesaplar.
- Göndermeden önceki izin, adres ve kural kontrolü SQL'dedir, çünkü kural zaten SQL'e çevrilir.

## Interface'ler

- Onu kullanan `application` paketi tanımlar. Küçüktür ve use case'in ihtiyacına göredir; tablo başına repository yazılmaz.
- Metot adı bir iş adımıdır.
- Her tip yalnızca kullandığı metotları ister: `campaign.Store` yazar, `campaign.ReadStore` okur; `composer.Store` isteklerin, `composer.GeneratorStore` AI işinindir.
- **`Tx`:** Çok nesneli `delivery` akışlarının adımlarını sunar (D38). Zincirin sonu tek adımdır, `ContinueChain`: işi bitirir, bekleyene bakar, sonrakini ekler. Log ve metriği, `Transact` başarıyla dönünce use case yazar.
- `Transact` gövdesinde metodun alıcısı (`s`, `r`) kullanılamaz; bir test bunu denetler.
- "Bu olay bu durumu neye çevirir?" kararını `domain` verir. SQL yalnızca seçer, kilitler ve koşullu yazar.
- LLM'in gerçek ve mock hali aynı interface'i uygular; `AI_API_KEY` varsa `cmd` gerçeğini bağlar (D37). Mesaj provider'ının tek uygulaması HTTP istemcisidir; her iki modda da `mock-provider` programına gider. Sözleşme örnekleri `internal/contract/testdata/provider/` altındaki elle yazılmış JSON dosyaları ve sabit bir imza örneğidir; istemci, webhook girişi ve mock bunlara karşı test edilir. Ekranla ortak örnekler `internal/contract/testdata/api/` altındadır: yanıtları Go testi, istekleri `web/` testi üretir, öteki taraf okur (D60).

## Kurulum ve yaşam döngüsü

```go
func run() error {
	base, err := bootstrap.Open(ctx, cfg.Base) // telemetry, Postgres, migrations, seed, Valkey
	if err != nil {
		return err
	}
	defer base.Close() // reverse order, telemetry last
	// wire use cases, adapters and presentation by hand
	return bootstrap.Run(ctx, components...)
}
```

- `bootstrap.Open` yalnızca `api` ve `worker`'ın ortak parçalarını açar. Fiber'ı `api`, River worker'larını ve LLM'i `worker` kendi `main` dosyasında bağlar. `mock-provider` yalnızca `Run`'ı kullanır.
- River sırası: pool, yalnızca ekleyen client, use case'ler, worker'lar, çalışan client.
- `Run`; `signal.NotifyContext`, `WithCancelCause` ve `WaitGroup.Go` ile yazılır. İlk hata hepsini durdurur. Kapanma süresi, iptal edilmiş context'ten değil `WithoutCancel` üzerinden kurulur. Süreler [spec §2](../spec.md)'dedir.
- SSE okuyucusu isteğin context'ine bağlıdır. Arka plan yazmaları (kabul kaydı) `WaitGroup` ile beklenir.
- Her programın kendi config tipi vardır. Use case config almaz, gereken değeri alır; testler süreleri de böyle verir.

## Hatalar

```go
// domain: no HTTP here
var ErrStaleVersion = &Error{Kind: Conflict, Code: "stale_version"}
```

| `Kind` | HTTP |
|---|---|
| `Invalid` | 400 |
| `NotFound` | 404 |
| `Conflict` | 409 |
| `Unprocessable` | 422 |
| Diğer her hata | 500 `internal` |

- **Çeviri** yalnızca `httpapi`'deki Fiber `ErrorHandler`'dadır; Fiber'ın 404 ve 413 yanıtları da oradan geçer. Kodlar [spec §8](../spec.md)'dedir.
- **Provider sonucu Go hatası değil, `domain` değeridir:** `Accepted`, `RateLimited`, `Unavailable`, `AuthFailed`, `Misconfigured`, `RecipientInvalid`, `RequestRejected`, `Unknown`. `infrastructure/provider` HTTP yanıtını buna çevirir, sonraki durumu `domain` seçer. Varsayılan `Unknown`'dır.
- **AI hatası** `infrastructure/llm`'de tipli hale gelir. Tek tekrara `application/composer` karar verir, çünkü metnin akmaya başlayıp başlamadığını o bilir.
- **River:** Hata yalnızca veritabanı hatası, beklenmeyen hata veya kapanmada döner. `JobSnooze` ve `JobCancel` kullanılmaz. İş içindeki tek veritabanı tekrarı, provider yanıtından sonraki kayıttır; HTTP isteğinde tekrar yoktur.
- **Log:** Alt katman `%w` ile sarar, loglamaz. HTTP `ErrorHandler`, worker middleware'i veya hatayı bilerek yutan kod loglar.

| Durum | Düzey |
|---|---|
| Beklenen 4xx | `info`, yalnızca kod |
| River'ın yeniden deneyeceği hata; yutulan Valkey hatası (sayaçla) | `warn` |
| 500, işin son denemesi, panic | `error` |

- **Kişisel veri:** `json/v2` hatası ve provider'ın hata gövdesi `%w` veya `%v` ile sarılmaz; yerine kod ve bayt konumu yazılır.
- **Panic:** HTTP'de `recover` middleware'i, işte River yakalar. `Run`'ın parçalarında yakalanmaz; Compose süreci yeniden başlatır (`restart: unless-stopped`). Tek istisna kabul kaydını yazan goroutine'dir: yakalar, loglar ve sayar. Kodumuz `panic` çağırmaz.

## İz ve log

```go
func (p *Preparer) PrepareRecipients(ctx context.Context, id domain.CampaignID) (err error) {
	ctx, span := obs.Start(ctx, "delivery.prepare", obs.Campaign(id)) // fields reach child spans and logs
	defer func() { obs.End(span, err) }()
```

- **Nerede:** Dışarıdan çağrılan her use case metodu ve [spec §11](../spec.md)'deki anlamlı adımlar. `domain`'de ve elle yazılmış SQL metotlarında span açılmaz.
- **Kurulum** `infrastructure/telemetry`'dedir: iz başlatma kuralı (sampler), `batch_id`'yi iz kimliği yapan üretici ve ortak alanları span'e ve loga kopyalayan işleyiciler.
- **River:** Logger'ı `warn` düzeyindedir; iş hatasını bizim middleware'imiz iziyle bir kez loglar. Aynı middleware işi, onu ekleyen isteğin izine bağlar ve `otelriver`'dan önce durur.
- **Fiber:** OTel eklentisinde `WithClientIP(false)`.

## Testler

- Domain ve use case testleri kendi paketinde, süreç testleri `internal/test/`, uçtan uca testler `internal/test/e2e/` altındadır. `make test-go` uçtan uca testleri çalıştırmaz, `make test` hepsini çalıştırır. Ortak yardımcılar `internal/test/testkit`'tedir: şablondan veritabanı, kilitle yarış, worker süreci, ortak son kontrol. Yalnızca `_test.go` dosyaları import eder.
- Türler ve kurallar [spec §12](../spec.md)'dedir.

## Kütüphane ayarları

- **JSON:** `encoding/json/v2`, Fiber'a `JSONEncoder` ve `JSONDecoder`, pgx'e `JSONBCodec` ile bağlanır. `RejectUnknownMembers` AI çıktısında ve ekran isteklerinde açık, webhook ve provider yanıtında kapalıdır. Eksik alanı hiçbir ayar yakalamaz, doğrulama kodu kontrol eder.
- **valkey-go:** `ForceSingleClient`, `DisableRetry` ve `valkeyotel.WithClient`. İlk kurulumda client ile birlikte dönen bağlantı hatası loglanır, açılışı durdurmaz.
- **Provider istemcisi:** Süreç başına tek `http.Client`, `CheckRedirect` yönlendirmeyi izlemez.

## Transaction

pgx ile elle yazılır, ORM yoktur. Tek adımda kaydedilen değişiklik tek metotla kaydedilir. Birçok nesneyi değiştiren `delivery` akışı adımlarını kendisi sıralar (D38):

```go
err := s.store.Transact(ctx, func(tx Tx) (err error) {
	saved, err = closeTurn(ctx, tx, job, turn, batch, outcome, now)
	return err
})
```

- `closeTurn` düz bir fonksiyondur: kilitler, `domain`'e karar verdirir, yazar. Store'u ve provider'ı göremez; bir test bunu denetler.
- `Tx` metotları kilit sırasıyla dizilidir (D55, [spec §6](../spec.md)). Sırayı bozan adım, kanalı kaydedilmeyen kişi, sayacı eksik kanal ve kampanyasına bakılmayan kapanış transaction'ı geri aldırır.
- `Tx` metotları bütün satırları birden alır; döngü içinde sorgu atılmaz (D54). `TestStore_MoreCampaignsNeedNoMoreRoundTrips` bunu denetler.
- Log ve metriği commit'ten sonra use case yazar.
- **Hazırlıkta** (AI ve elle düzenleme) kilit alınmaz: use case okur, `domain` karar verir, kayıt `version` koşuluyla yazılır.
- Her yazma, okunan eski durumu koşul olarak taşır (D40) veya satır kilidi altındadır.
- River işi aynı transaction'a `infrastructure/river` üzerinden eklenir. Sıra `JobCompleteTx`, bekleyene bakış, `InsertTx`'tir. Bu sıra `ContinueChain` içindedir ve tek yerdedir.
- Aynı kayıttaki kendi sorgularımız pgx `SendBatch` ile birlikte gönderilebilir. River çağrıları, `BEGIN` ve `COMMIT` ayrı round trip'tir.
- `JobCompleteTx`, client'ı River'ın worker context'inden alır. Onu çağıran metotların testi gerçek bir River worker'ı içinde çalışır.

## Sorgular ve migration'lar

- Bütün SQL `infrastructure/postgres` içinde pgx ile elle yazılır, sqlc yoktur. Her sorgu gerçek Postgres'le test edilir.
- Segment kuralını SQL'e çeviren tek fonksiyon vardır. Sayım, hazırlama ve son kontrol onun ürettiği parçayı kullanır.
- Kolon ve operatör adları koddaki sabitlerden, değerler `$1` parametrelerinden gelir.
- Migration dosyaları `infrastructure/postgres/migrations/` altındadır ve binary'ye gömülür. River'ın tabloları `rivermigrate` ile, `Schema: "river"` ayarıyla kurulur.
- Açılış sırası tek fonksiyondadır; `api` ve `worker` aynısını çağırır: kilit, goose, River, seed, kilidi bırakma.

## Üç akış

| Adım | Kampanya oluşturma | 100 kişilik gönderim | Webhook işleme |
|---|---|---|---|
| Giriş | `httpapi` | `worker` | `httpapi` olayları kaydeder, `worker` işler |
| Use case | `composer` | `delivery` | `delivery` |
| Karar (`domain`) | İstek geçerli mi | Yanıtın sınıfı, satırların yeni durumu | Olayın her satırı neye çevirdiği |
| Tek transaction | `campaigns`, `ai_calls`, AI işi | Provider'dan önce: son kontrol ve `sending`. Sonra: durumlar, sayaçlar, biten iş, sonraki iş | Gönderim, sayaç, izin, kapalı adres, kanal, kampanya, `processed_at` |
| Transaction dışı | Yok | Provider çağrısı, Valkey kabul kaydı | Yok |
