# Eski worker'ın geç yazdığı sonuç

Type: research
Status: claimed

## Question

Postgres 60 saniyeden uzun kapalı kalırsa, eski worker'ın geç yazdığı iş sonucu, işin yeni denemesini bitmiş gösterebilir mi?

"River'da işin sahibi ve çökme sonrası kurtarma" araştırması bunu River'ın kaynak kodundan çıkardı, ama üretmedi.

- Uygulamanın gerçek işleriyle ve gerçek Postgres ile üretilir: gönderim, alıcı hazırlama, AI üretimi, webhook işleme.
- Olursa ne bozulur: zincir kopar mı, kişi işsiz kalır mı, mesaj iki kez gider mi? 5 saniyelik yedek iş bunu toparlar mı?
- Hata görülürse düzeltme seçenekleri yazılır. Karar kullanıcınındır, çünkü D15 ve D19'u etkileyebilir.
