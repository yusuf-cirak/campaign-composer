# Smart Campaign Composer

Pazarlamacının doğal dilde yazdığı istekten segment kuralı, SMS ve email üreten, sonra mock provider'a gönderen uygulama. Go, React, Postgres, Valkey.

Öncelik sırası: güvenli, güvenilir, sonra çalışan. Gereksiz AI çağrısı ve gereksiz retry para kaybıdır.

## Belgeler

- [DECISIONS.md](DECISIONS.md): Geçerli son kararlar ve kısa nedenleri. Tasarımı etkileyen bir değişiklikten önce ilgili `D` maddesini oku.
- [adr/](docs/adr/): Elenen seçenekler, neden seçilmedikleri ve ölçümler. Bir kararı değiştirmeden veya yeni bir araç önermeden önce ilgili ADR'ı oku.
- [GLOSSARY.md](GLOSSARY.md): Terimler ve koddaki karşılıkları. İsim verirken bunları kullan.
- [spec.md](docs/spec.md): Tablolar, durumlar, akışlar, API. Kod yazmadan önce ilgili bölümü oku.
- [backend-notes.md](docs/design/backend-notes.md): Ekranın backend'den beklediği işler. Bir ticket'ı bitirmeden o ticket'ın satırlarını kontrol et ve işaretle.
- [issues/](docs/issues/): Ticket'lar. Önündeki ticket'ları bitmiş olan en küçük numaradan devam et. Ticket, bütün kabul kriterleri kanıtlanıp işaretlenince biter; o zaman `Status: done` yap.

Kod bir kararla çelişirse dur ve sor. Karar değişirse aynı değişiklikte `DECISIONS.md`, ilgili ADR, `spec.md` ve etkilenen ticket'lar güncellenir.

## Komutlar

Bu komutlar case'in şartıdır; adları ve davranışları korunur.

| Komut | Davranış |
|---|---|
| `docker compose up` | Tek komutla her şeyi açar: servisler, migration, 10.000 müşterilik seed, mock provider |
| `make test` | Linter, bütün backend ve arayüz testleri ve `make test-e2e`, birlikte. Docker yeterlidir, API key gerekmez. Bitince açtığı container, ağ ve volume'ları siler |
| `make test-e2e` | `docker compose` ortamına karşı uçtan uca Go testi. Docker yeterlidir, tarayıcı kullanmaz. Aynı temizliği yapar |
| `make eval` | Gerçek LLM ile eval. Para harcar: çalıştırmadan önce tahmini maliyeti söyle ve onay al |

## Teslim edilecekler

- `README.md`: projeyi hiç bilmeyen birine anlatım, kurulum, mimari özeti ve bilinen sınırlar
- `DECISIONS.md`: önemli kararlar ve nedenleri
- `ai-sessions/`: Claude Code'un ham `.jsonl` oturum kayıtları, dizini [ai-sessions/README.md](ai-sessions/README.md). Son değişikliklerden sonra kayıtları yenile. Commit'ten önce email, yerel kullanıcı adı ve anahtarı maskele; konuşmayı kısaltma

## Değişmez kurallar

- **LLM çıktısı güvenilmeyen girdidir.** Backend doğrular. SQL'i backend kurar, değerler parametre olur.
- **AI kişisel veri görmez.** Prompt, telefon ve email loglara yazılmaz.
- **Retry tek katmandadır ve bizim kodumuzdadır.** Kullanılan kütüphanenin kendi retry'ını kapat.
- **River işi tekrarlar, mesajı tekrarlamaz.** Yeniden başlayan gönderim işi sırayla Postgres'e, Valkey'e ve provider'a bakar. Yeniden başlayan AI işi önce kayıtlı yanıta bakar; AI'ı en fazla bir kez daha çağırır.
- **Valkey yardımcıdır, gerçek kayıt Postgres'tedir.** AI metninin canlı akışını ve provider'ın kabul kayıtlarını tutar. Valkey'de kayıt yoksa "gitmedi" sayılmaz, provider'a sorulur. Valkey kapalıyken gönderim sürer.
- **Kabul teslim değildir.** Kesin sonuç webhook'la veya kontrol işiyle gelir. Webhook geç, çift, sırasız gelebilir veya hiç gelmeyebilir; imzası doğrulanmadan işlenmez.
- **İzin, retry dahil her gönderimden hemen önce kontrol edilir.**
- **Tekilliği ve durum geçişlerini Postgres garanti eder:** unique key ve koşullu `UPDATE`. "Önce kontrol et, sonra yaz" yarışa açıktır. Gönderim sırasında önce kampanya kanalı kilitlenir (D55).
- **Docker soketini yalnızca `gate` görür** ve o yalnızca sabit listedeki servisleri ve süreleri bilir (D64). Tarayıcıdan istek alan kod Docker'a erişmez.
- **Senaryo koşusu para harcamaz,** canlı modda da (D65). Uygulama koduna "ölmüş gibi yap" dalı girmez.
- **Mesajlar yalnızca mock provider'a gider,** canlı modda da.
- **Anahtarlar `.env` dosyasındadır.** `AI_API_KEY` varsa canlı, yoksa test modu. Repoya yalnızca `.env.example` girer.

## Mimari

Repo kökünde `backend/` (Go) ve `web/` (React) durur; `make` ve `docker compose` kökten çalışır. Aşağıdaki Go yolları `backend/` altındadır.

Tek Go projesi, clean architecture (D38): `presentation` ve `infrastructure` → `application` → `domain`. Modular monolith kullanılmaz. Backend kodu yazmadan önce [docs/design/backend.md](docs/design/backend.md) dosyasını oku.

- `api`, `worker`, mock provider, `runner` ve `gate` ayrı süreçlerdir. `cmd/` altı yalnızca bağlantıları kurar, iş kuralı içermez.
- Durum değişikliği ve onu izleyen River işi aynı transaction'da yazılır.
- Tek adımda kaydedilen değişiklik tek metotla kaydedilir. Birçok nesneyi değiştiren `delivery` akışları `Transact` kullanır; gövdesi dıştaki store'u göremeyen düz bir fonksiyondur (D38). Transaction'ı `infrastructure/postgres` pgx ile yazar, ORM kullanılmaz.
- Uygulamanın yazdığı her tablonun `domain`'de bir modeli vardır (D54).
- Interface'i kullanan use case paketi tanımlar. Tablo başına repository yazılmaz.
- Design pattern yalnızca somut bir sorunu çözüyorsa kullanılır.

| Sorumluluk alanı | Kapsadığı |
|---|---|
| `audience` | Müşteriler, davranışlar, izinler, kapalı adresler, katalog, kural doğrulama ve SQL |
| `composer` | LLM çağrıları, prompt'lar, çıktı kontrolü, AI bütçesi |
| `campaign` | Kampanya durumu, düzenleme, başlatma, ekrana sunum |
| `delivery` | Gönderim kayıtları, limit, retry, provider istemcisi, webhook, kontrol işi, iptal, sayaçlar |

## Kullanılacak skill'ler

İlk düzenlemeden önce Skill aracıyla yükle. İşe uyan her satırı uygula.

**Backend**

| İş | Skill |
|---|---|
| Her backend işi | `yusufcirak-skills:backend-engineering` ve işe uyan bütün `references/` dosyaları |
| Her Go işi | `golang-how-to` (diğerlerini seçer), `golang-code-style`, `golang-naming`, `golang-error-handling`, `golang-safety`, `golang-security` |
| Paket ve katman yapısı | `golang-project-layout`, `golang-design-patterns`, `golang-structs-interfaces`, `golang-dependency-injection` |
| Worker, limit, kapanma | `golang-concurrency`, `golang-context` |
| Postgres | `golang-database` |
| Test | `golang-testing` |
| İz, metrik, log | `golang-observability` |
| Claude çağrısı, prompt, eval | `claude-api` |

**Frontend**

| İş | Skill |
|---|---|
| Her frontend işi | `modern-web-guidance`, `emil-design-eng`, `shadcn` |
| Yeni ekran veya yeniden tasarım | `frontend-design`, `design-taste-frontend`, `ui-taste`, `ui-ux-pro-max`, `impeccable` |
| React ve TypeScript | `vercel-react-best-practices`, `vercel-composition-patterns`, `typescript-advanced-types` |
| Yönlendirme ve sunucu verisi | `router-core`, `router-query` |
| Biten ekranın kontrolü | `web-design-guidelines`, `break-ui` |

Skill ile `DECISIONS.md` çelişirse karar geçerlidir.

## Test

- Testler LLM interface'inin mock halini, ama gerçek Postgres ve Valkey container'ı kullanır.
- Eşzamanlılık, retry, limit ve çökme davranışı, hatayı gerçekten üreten bir testle kanıtlanır. Mock provider bunun için senaryo alır.
- Postgres, Valkey ve River taklit edilmez. Yarış satır kilidiyle üretilir, sabit süre beklenmez (D62).
- Playwright veya başka bir gerçek tarayıcı kullanılmaz. Arayüz testleri jsdom'da çalışır, yerleşim gözle kontrol edilir (D53).
- Kesin sayı bekleyen testlerde izin değiştirici worker kapatılır.
- Test hızı şart koşmaz; sonucu bilgisayara bağlı olur (D62). Süre yalnızca bozuk davranışı ayırt eden tek işaretse ve bol payla sınanır.
- Zamana bağlı testlerde sabit tarih yerine şimdiki ana göre hesaplanan tarih kullanılır.

## Çalışma biçimi

- Kullanıcıyla ve belgelerde Türkçe, kod ve kod yorumlarında İngilizce kullan. Arayüz metinleri Türkçedir.
- Kullanıcının önerdiği tasarımı çürütmeye çalış: nerede kırılacağını somut senaryoyla göster, daha sağlam seçenek öner.
- Açık bir karar varsa seçenekleri ve önerini sun, kararı kullanıcı verir. Son kararı ve kısa nedenini `DECISIONS.md` dosyasına, elenen seçenekleri `docs/adr/` altına yaz ve maddeden bağlantı ver.
- Commit'i büyük bir iş (örneğin bir ticket) bitip kontrolleri geçince at. Mesaj İngilizce, kısa ve özdür; neyin değiştiğini anlatır: `feat: send campaigns through one chain per channel`.
- Performans ve kütüphane iddialarını ölçüm veya resmi dokümanla destekle, kaynağını belirt.

## Agent skills

### Issue tracker

Spec ve ticket'lar `docs/` altında markdown dosyalarıdır. Bkz. `docs/agents/issue-tracker.md`.

### Triage labels

Beş varsayılan etiket kullanılır. Bkz. `docs/agents/triage-labels.md`.

### Domain docs

Tek bağlam: `GLOSSARY.md`, `DECISIONS.md` ve `docs/adr/`. Bkz. `docs/agents/domain.md`.
