# Transaction ve kilit sırası

Type: grilling
Status: open
Blocked by: 02, 03

## Question

Hangi işlem hangi transaction'da, hangi kilit sırasıyla yapılır?

- **Kampanya `sending` durumunda kalabilir:** SMS'in ve email'in son satırları aynı anda biterse iki transaction da öbür kanalı sürüyor görür. Öneri: tamamlanma kontrolünden önce `campaigns` satırını kilitlemek.
- **Kanal kapanmayabilir:** Son iki satır farklı durumlardan çıkarsa ortak sayaç satırı olmayabilir. Öneri: `campaign_channels` satırını kilitlemek.
- `deliveries`, `campaign_stats`, `campaign_channels`, `campaigns`, izin ve kapalı adres için tek kilit sırası.
- Tamamlanmış ama kapanmamış kampanyayı bulan bir kontrol gerekir mi?
- Gönderim turunun transaction sınırları; provider ve AI çağrılırken açık transaction olmaması.
- Zincirin sonraki işinin nasıl ekleneceği (araştırmanın sonucuna göre).
- Hazırlamada ID'leri Go'ya 5.000'er sayfa taşımak yerine `INSERT … SELECT`. `ON CONFLICT DO NOTHING` ve `expanded_at` kalır; süresi ölçülür.

"River, Fiber ve loglama araçlarının doğrulanması" araştırmasından gelenler:

- **"Zinciri uyandır" işlemi:** İleri tarihli tur varken başlatma, `resume`, yeni tekrar ve periyodik iş zinciri hemen başlatamıyor. Öneri: hepsi aynı fonksiyonu kullanır; ekleme atlandıysa ve bekleyen iş `scheduled` ise `JobRetryTx` çağrılır.
- **Zincir kuralları:** Önce biten iş, sonra yeni iş. Zincir içinde atlanan ekleme hata sayılır ve rollback yapılır. Transaction hatası hep worker'dan döner.
- **D19'daki "yaklaşık 1 dakika":** Ölçüm 78-79 saniye. Metin mi düzeltilsin, kurtarma süresi mi değişsin? Gönderim worker'ının `NextRetry` değeri ne olsun?
- Kampanya, çalışan tur "bekleyen yok" dedikten hemen sonra başlarsa periyodik iş onu yaklaşık 5 saniyede toparlar (çıkarım). Kabul edilir mi?

"Clean architecture'ın klasör ve katman yapısı" kararından gelenler:

- Transaction tek bir kayıt metodunun içindedir ve use case onu görmez. Webhook'ta karar `domain`'de verildiği için satırlar önce okunur. İki yol var: kilitsiz okuyup eski durumu koşul yaparak yazmak (uymayan olay işlenmemiş kalır, sonraki turda yeniden okunur) veya kayıt metoduna, kilitli satırlar üzerinde çalışan saf bir karar fonksiyonu vermek. Hangisi?

"Domain modeli" kararından gelenler:

- Kampanya durumunu artık ayrı iş değil, son kanalı kapatan transaction yazar; yukarıdaki `campaigns` kilidi bu yüzden zorunludur.
- **Hazırlama sırasında kitle 0'a düşerse** (örneğin herkes iznini kapattı) hiçbir gönderim yazılmaz ve kanalı kapatacak "son satır" hiç gelmez. Hazırlamayı bitiren transaction bu kanalı kendisi mi `completed` yapsın?
