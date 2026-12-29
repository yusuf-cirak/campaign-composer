# Smart Campaign Composer

Pazarlamacı isteğini doğal dilde yazar. AI bu istekten müşteri kitlesini, SMS'i ve email'i çıkarır; pazarlamacı kontrol edip başlatır. Mesajlar yalnızca projedeki sahte gönderim servisine gider ve sonuçlar ekranda canlı görünür.

## Kurulum

Gereken: Docker ve Compose v2. Komut satırı kısayolları için ayrıca `make` ve bir POSIX kabuğu (Windows'ta Git Bash). API anahtarı gerekmez.

```sh
docker compose up
```

İlk açılış imajları derler ve 10.000 örnek müşteri yazar. Sayfa: <http://localhost:8080>

| Adres | Ne var |
|---|---|
| <http://localhost:8080> | Uygulama. API aynı adreste `/api` altındadır |
| <http://localhost:3300> | Grafana, giriş istemez. **Kampanya** ve **Sistem** dashboard'ları hazır gelir |

Postgres, Valkey, worker ve sahte servis dışarıya açılmaz. Port doluysa `.env` içinde `WEB_PORT` ve `GRAFANA_PORT` değiştirilir. Her şeyi verisiyle silmek için: `docker compose down -v`.

Windows'ta derleme `additional privileges requested` hatası verirse kabuk klasöre küçük harfle (`c:\`) girmiştir; `cd C:\...` ile büyük harfle gir.

**Docker yetkisi:** `gate` servisi Docker soketini görür; bu, bilgisayarda tam yetki demektir. Yalnızca bu projedeki `api`, `worker`, Postgres ve Valkey'i kısa süre kapatıp açar, dışarıdan erişilemez. İstemiyorsan veya soket bağlanamıyorsa `.env` dosyasına `SCC_DOCKER_SOCKET=/dev/null` yaz; uygulamanın kalanı aynı çalışır, yalnızca servis öldüren arızalar kapanır.

Soket bulunamadığı için servis öldüren arızalar kapalıysa yolu kendin ver:

```sh
# Windows (PowerShell)
$env:SCC_DOCKER_SOCKET="//var/run/docker.sock"; docker compose up -d
# Mac ve Linux
SCC_DOCKER_SOCKET=/var/run/docker.sock docker compose up -d
```

### Test modu ve canlı mod

Anahtar yoksa uygulama **test modunda** açılır: yalnızca hazır örnekler çalışır, yanıtlar önceden yazılmıştır, para harcanmaz. Kitle sayıları ve gönderim yine gerçektir.

Serbest metin için `.env.example` dosyasını `.env` adıyla kopyala, `AI_API_KEY` alanına Anthropic anahtarını yaz ve `docker compose up` komutunu yeniden çalıştır. Günlük AI harcaması 5 $ olunca çağrılar durur (`SCC_AI_DAILY_BUDGET_USD`). Bütün ayarlar `.env.example` içinde açıklanır.

## Denenecek istekler

Örnekler ana sayfada düğmedir; tıklayınca kutuyu doldurur, göndermez.

| Örnek | Ne gösterir |
|---|---|
| Terk edilen sepet | İki kanal, davranış ve şehir koşulu |
| Dolu sepetler (SMS) | Tek kanal, tutar toplamı |
| Uygulama kullananlar (email) | Tek kanal, ziyaret koşulu |
| Sadık müşteriler | İki kanal, en büyük kitle |
| Kimsenin uymadığı kitle | 0 kişi, başlatma kapalı kalır |
| Desteklenmeyen koşul | Veride olmayan bilgi, pazarlamacıya sorulur |
| Kampanya olmayan istek | Prompt injection denemesi, reddedilir |

Canlı modda örneğin: "Son 2 ayda ayakkabı alan ama bu hafta hiç gelmeyen Ankara'daki kadınlara %20 indirim duyur, sadece SMS."

Gönderim kanal başına saniyede 100 kişidir. Sahte servis bilerek hata üretir. Telefonu kapalı kişiler 5, 10 ve 20 saniye sonra yeniden denenir. Sonucu kaybolan SMS'ler 5 dakika sonra sorulduğu için kampanyanın bitmesi birkaç dakika sürebilir.

## Senaryo modu

Üst menüdeki **Senaryo modu** sistemi gerçekten bozar ve verdiği sözleri tutup tutmadığını gösterir. Provider hatası, webhook sorunu, AI hatası veya `worker`, `api`, Valkey ve Postgres ölümü zaman çizgisine konur; koşu kendi kampanyasını başlatır, 3.000 SMS ve 5.000 email gönderir. AI arızalarında mesaj gönderilmez.

- **Sonuç kanıta dayanır.** Her söz provider'ın kaydı, Postgres ve servis olayları karşılaştırılarak denetlenir: Tutuldu, Bozuldu, Denenmedi veya Bilinen sınır. Arıza etki etmediyse "Tutuldu" yazılmaz.
- **Hepsini çalıştır** 18 hazır senaryoyu sırayla oynatır, yaklaşık 37 dakika sürer.
- **Para harcanmaz,** canlı modda da. Mesajlar yalnızca sahte servise gider.
- Koşu sürerken gönderilen başka kampanyalar da arızalardan etkilenir. Süren kampanya varken koşu başlamaz.

Sonuç ekranındaki bağlantı aynı zaman aralığını Grafana'da açar; arızalar orada işaretlidir.

## Mimari

```mermaid
flowchart LR
  web[web: React + nginx] -->|HTTP, SSE| api
  api --> pg[(Postgres)]
  api --> vk[(Valkey)]
  pg -->|River işleri| worker[worker x3]
  worker --> pg
  worker --> vk
  worker --> llm[LLM]
  worker --> mock[mock-provider]
  mock -->|imzalı webhook| api
  web -->|senaryo modu| runner
  runner -->|arıza planı| mock
  runner -->|kampanya, sayılar| api
  runner --> pg
  runner -->|sabit listeden kapat, aç| gate
  gate -->|Docker soketi| docker[Docker]
```

- **AI SQL yazmaz.** AI yapılandırılmış bir kural döner. Backend kuralı izin verilen alanlarla doğrular, SQL'i kendisi kurar, değerleri parametre olarak verir. AI müşteri verisi görmez.
- **Durum ve iş birlikte yazılır.** Kampanyanın durumu ve onu ilerleten River işi aynı Postgres transaction'ındadır. Süreç ölürse kampanya yarıda kalmaz.
- **Gönderim kanal başına tek zincirdir.** Her tur 100 kişiyi `sending` yapar, sonra gönderir. İzin her turdan hemen önce okunur.
- **Belirsiz sonuç körlemesine tekrarlanmaz.** Yanıt gelmezse önce Valkey'e ve provider'a "bu gitti mi" diye sorulur. Öğrenilemezse kişi "Doğrulanamadı" olur.
- **Kabul teslim değildir.** Kesin sonuç imzalı webhook'la, gelmezse kontrol işiyle öğrenilir.

`backend/` Go kodunu, `web/` arayüzü, `deploy/` Grafana dashboard'larını tutar. Backend clean architecture izler: `internal/domain` (kurallar), `internal/application` (use case'ler), `internal/infrastructure` (Postgres, River, Valkey, LLM, provider), `internal/presentation` (HTTP, işler). `cmd/` yalnızca bağlantıları kurar.

- [DECISIONS.md](DECISIONS.md): kararlar ve nedenleri
- [docs/adr/](docs/adr/): elenen seçenekler ve ölçümler
- [docs/spec.md](docs/spec.md): tablolar, durumlar, akışlar, API
- [GLOSSARY.md](GLOSSARY.md): terimler

## Testler

| Komut | Ne yapar |
|---|---|
| `make test` | Backend (race detector ile) ve arayüz testleri. Gerçek Postgres ve Valkey açar, bitince siler |
| `make test-e2e` | Bütün servisleri dört ayrı Compose projesinde açar: üç senaryo koşusu, saat atlaması, canlı yayın, dashboard. Yaklaşık 4 dakika |
| `make check` | Linter, `make test` ve `make test-e2e` birlikte. Yaklaşık 5 dakika, 7 GB bellek |
| `make eval` | 40 Türkçe örneği gerçek modelle ölçer. **Para harcar:** önce tahmini yazar, onay bekler. Anahtar ister |
| `make lint` | golangci-lint |

İlk koşu imajları ve bağımlılıkları indirdiği için uzun sürer.

## Bilinen sınırlar

- **Eval gerçek modelle henüz çalıştırılmadı.** Prompt'ların gerçek doğruluğu ölçülmedi; testler sahte Claude sunucusu kullanır.
- **Giriş yoktur.** Kampanyalar tarayıcıdaki bir cookie'ye bağlıdır; cookie silinirse kampanyalara ulaşılamaz.
- **Tek `api` kopyası çalışır.** Worker sayısı artırılabilir.
- **Aynı kişiye iki kampanya mesaj atabilir.** Kampanyalar arası tekrar kontrolü yoktur.
- **Email'deki çıkış metni yalnızca metindir,** çıkış sayfası yoktur.
- **Sahte servis durumunu bellekte tutar.** Yeniden açılırsa önceki mesajları hatırlamaz; sonucu bilinmeyen kişiler "Doğrulanamadı" olabilir.
- **Senaryo koşusu sınırları bilerek kısaltır.** Sonucu gelmeyen mesaj normalde 5 dakika sonra sorulur, koşuda 20 saniye sonra.
- **Senaryo modu tek bilgisayar içindir.** Docker'a erişen `gate` yüzünden üretim ortamına konmaz.
- İleri tarihli gönderim, başlatılmış metni değiştirme ve HTTPS yoktur.
