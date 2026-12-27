# Domain'in kavramları ve tablo karşılıkları

Type: grilling
Status: resolved

## Question

`domain` hangi nesnelerden oluşur ve her tablo nerede karşılık bulur?

- Kapalı adres, izin ve kanalın gönderim durumu hangi kuralı korur; hangisi nesne, hangisi düz değerdir? D54 "durumu olan dört nesne vardır" der, bu madde değişir.
- Hangi nesneler birlikte değişmek zorundadır, yani aggregate sınırları nerededir?
- `Delivery` kampanyasını ve kanalını taşımalı mı?
- Müşteri, davranış, AI bütçesi ve webhook olayı `domain`'e girer mi?
- Provider'ın hata kodları provider adaptörüne taşınır mı?
- Sonuç, 12 tablonun her birini bir domain nesnesine, okuma modeline veya altyapı kaydına bağlayan listedir.

## Answer

Kullanıcı 27 Aralık 2026'da onayladı.

**Kural:** Uygulamanın satır eklediği veya değiştirdiği her tablonun `domain`'de bir modeli vardır; tek bir yer kullansa bile. Seed de uygulamadır, bu yüzden 12 tablonun hepsi kapsama girer. River'ın ve goose'un kendi tabloları bizim değildir, kapsam dışıdır.

| Tablo | Model | Türü | Koruduğu kural |
|---|---|---|---|
| `campaigns` | `Campaign` | Nesne | Düzenleme, başlatma koşulları, üretim kilidi, `version` |
| `ai_calls` | `Generation` | Nesne | En fazla 2 çalıştırma, tek düzeltme, tekrar dene |
| `campaign_channels` | `CampaignChannel` | Nesne | İptal ve kapanış |
| `campaign_stats` | `CampaignChannel` içindeki sayaçlar (`StatusCount`) | Nesnenin parçası | Sayaçlar gönderimlerle birlikte değişir, kanal onlara bakarak kapanır |
| `deliveries` | `Delivery` | Düz değer | Bir mesajın durumu ve tekrar hakkı |
| `channel_state` | `SendChain` | Yeni nesne | Yeni bekleme eskisini kısaltmaz, sağlıklı yanıt hata serisini bitirir |
| `address_blocks` | `AddressBlock` | Yeni nesne | Not edildi, kapandı, açıldı; bilinmeyen numara ikinci kampanyada kapanır |
| `customer_consents` | `Consent` | Yeni düz değer | Kayıt yoksa izin yoktur; izin değiştirici araya giren STOP'u geri alamaz |
| `ai_budget` | `AIBudget` | Yeni nesne | Ayrılan ve harcanan toplam günlük limiti aşmaz |
| `webhook_events` | `WebhookEvent` | Yeni düz değer | Olay bir kez işlenir; iş anlamı içindeki `Result`'tadır |
| `customers` | `Customer` | Yeni düz değer | Yalnızca seed yazar |
| `customer_behaviors` | `Behavior` | Yeni düz değer | Türü ve özellikleri katalogla doğrulanır; yalnızca seed yazar |

- **Sınırlar:** Nesneler birbirine yalnızca ID ile bağlanır. `Delivery`, `CampaignChannel` içinde liste değildir, ama yalnızca o kanal kilitliyken değişir. Bir transaction birden çok nesneyi değiştirebilir; webhook sonucu bunu gerektirir.
- **Modeli olmak, her satırı Go'ya yüklemek değildir:** Kitle sayımı ve alıcı hazırlama toplu SQL olarak kalır. Toplu SQL durum adlarını ve değerleri `domain`'den alır.
- **`Delivery`** kampanyasını ve kanalını taşır. `domain`, başka kanala ait gönderimi reddeder.
- **Sayaçlar** kanal kilitlendikten sonra kanalla birlikte okunur. Değişimi bugün `postgres`'teki `moveCounters` hesaplıyor; bu hesap `CampaignChannel`'a geçer.
- **Provider kodları** (`30005`, `21610` gibi) provider adaptöründe çevrilir. Çeviri olay işlenirken, `delivery` paketinin tanımladığı küçük bir interface ile yapılır. Tablolar ham kodu saklamayı sürdürür, böylece tanınmayan kod kaybolmaz.
- **Ad değişikliği:** Bugünkü `domain.Behavior` katalogdaki türü anlatır; `BehaviorType` olur. `Behavior` adı müşterinin tarihli eylemine kalır (`GLOSSARY.md`).
- **`Recipient`** tablo karşılığı değildir; son kontrol için müşteri, izin ve adresten o anda derlenen değerdir.

**Değişen eski karar:** D54'teki "durumu olan dört nesne vardır" ve "müşteri nesne değildir" cümleleri. Belgeler son ticket'ta güncellenir.
