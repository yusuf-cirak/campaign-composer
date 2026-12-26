# Backend kod tasarımı

Label: wayfinder:map

## Destination

Onaylanmış klasör ve katman yapısı, domain modeli, Postgres şema düzeni, kütüphaneler ve API sözleşmesi. Kararlar `DECISIONS.md`, ADR ve `docs/spec.md` dosyalarına, kod düzeni `docs/design/backend.md` dosyasına yazılır.

## Notes

- **Yalnızca karar üretilir.** Uygulama kodu yazılmaz. Araştırma için atılacak deneme kodu `research/` branch'inde kalır.
- **Kullanıcının kesin seçimleri** (26 Aralık 2026), ilgili ticket kapanınca `DECISIONS.md` ve spec'e işlenir:
  - Clean architecture. Modular monolith yok; design pattern yalnızca gerçek bir sorunu çözüyorsa kullanılır.
  - Fiber, zap, OpenTelemetry, valkey-go, koanf. JSON için her yerde Go'nun `encoding/json/v2` paketi; sonic ve rueidis kullanılmaz.
  - `wire` ve `errgroup` kullanılmaz. Bağımlılıklar elle kurulur, eşzamanlılık Go'nun kendi araçlarıyla yazılır.
  - Her katmanın trace'i vardır. Loglar içinde bulundukları span ve scope'un bilgisini kendiliğinden taşır, aynı bilgi tekrar yazılmaz.
- **Gönderim, retry, idempotency ve kurtarma kararları kesindir.** Sorun görülürse somut senaryoyla kullanıcıya gösterilir, kendiliğinden değiştirilmez. Kullanıcı 26 Aralık 2026'da durdurma ve devamı kaldırıp yerine iptali seçti (D44).
- **Frontend modeli nihai değildir.** `web/src/api/schema.ts` ihtiyacı gösterir. Domain ve yanıt tipleri backend'de doğru modellenir, frontend sonra uyarlanır.
- **Çalışma biçimi:** Her soruda öneri yazılır, kullanıcının fikri somut senaryoyla çürütülmeye çalışılır.
- **Skill'ler:** `CLAUDE.md` içindeki Backend tablosu. Karar ticket'larında `grilling` ve `domain-modeling`.

## Decisions so far

- [Clean architecture'ın klasör ve katman yapısı](issues/01-klasor-ve-katman-yapisi.md): dört katman, use case'ler alana göre üç pakette; use case transaction görmez, değişikliği tek metotla kaydeder.
- [River, Fiber ve loglama araçlarının doğrulanması](issues/02-kutuphane-dogrulamasi.md): seçilen araçlar tasarımı taşıyor, ama zincirin sırası ve uyandırılması, Valkey'in kapalı açılışı, tekrar eden JSON alanı ve iz bağlantısı ayrıca karar istiyor.
- [Domain modeli](issues/03-domain-modeli.md): durumu olan dört nesne, kopya tablo ve durum olayı yok; geçiş kuralı yalnızca `domain`'de, SQL okunan eski durumu koşul yapar.
- [Transaction ve kilit sırası](issues/04-transaction-ve-kilit.md): önce kampanya kanalı kilitlenir, karar kilit altında verilir; hazırlama tek transaction'dır, zincir önce işini bitirir sonra bekleyene bakar; durdurma ve devam yerine tek iptal vardır.
- [Postgres şeması ve sorgu yazımı](issues/05-postgres-semasi.md): davranışlar olay başına tek JSONB satırı oldu; gönderim ID'si `uuidv7()`, durumlar `CHECK`'li metin, izinler ayrı tablo, sorgular elle pgx.
- [Kütüphaneler, config ve bağımlılık kurulumu](issues/06-kutuphaneler-ve-kurulum.md): standart kütüphane öncelikli; ortak açılış `infrastructure/bootstrap` paketinde, AI anahtarı yalnızca `worker`'da, webhook'ta bilinmeyen alan reddedilmez.
- [Hata yönetimi](issues/07-hata-yonetimi.md): beklenen hata `domain`'de tipli, HTTP'ye tek yerde çevrilir, bir kez loglanır; nedeni tanınmayan toplu provider hatası kanalı iptal etmez, durdurur.
- [Webhook ve mock provider sözleşmesi](issues/09-webhook-ve-mock-provider.md): iki kanalda tek biçim; mock kendi tiplerini yazar, "bulunamadı" ancak bütün sayfalar okununca söylenir, bir saat yanıtsız kalan belirsiz kişi `unconfirmed` olur.
- [HTTP API ve SSE sözleşmesi](issues/08-http-api-ve-sse.md): aynı key her zaman güncel durumu döner, çalıştırma numarası sıfırlanmaz; Postgres okunamazsa akış kapanır, limit yalnızca AI başlatan isteklerdedir.
- [İz, log ve metrik](issues/10-gozlemlenebilirlik.md): her şey `campaign_id` ile birleşir; batch'in iz kimliği `batch_id`'dir, anlamlı her adımın ve her AI denemesinin span'i vardır.
- [Test yaklaşımı](issues/11-test-yaklasimi.md): yalnızca Docker gerekir, Go testleri container'da `-race` ile koşar; gerçek servisler taklit edilmez, yarış satır kilidiyle üretilir. Uçtan uca test ayrı `make test-e2e` komutundadır, Playwright kullanılmaz.
- [Spec ve uygulama ticket'larını güncelleme](issues/12-spec-ve-ticket-guncelleme.md): belgeler karşılaştırıldı, sırası yanlış kriterler taşındı, ekran değişiklikleri iki yeni ticket oldu.

## Not yet specified

Yok.

## Out of scope

- Uygulama kodu. `docs/issues/` altındaki ticket'larla yazılır.
- Frontend kod değişikliği. Yalnızca gereken değişikliklerin listesi çıkar.
- Bifrost'un gerçek AI ile denenmesi: `docs/issues/01-bifrost-denemesi.md`, para harcar ve ayrı onay ister.
