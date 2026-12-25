# Kişi kaydı `deliveries` tablosundadır

Çökmeden sonra kime gönderildiğini bilmek için kişi bazlı kayıt gerekir. Ekran bu tabloyu değil, aynı transaction'da güncellenen sayaçları okur.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D17.

## Elenen seçenekler

- Yalnızca batch aralıkları ve sayaçlar: yarım kalan batch'te çift gönderime yol açar.
- Cache'te günlük: sayaçla aynı transaction'da yazılamaz ve silinirse bilgi kaybolur. Valkey bu yüzden asıl kayıt değildir, yalnızca sonuçların kopyasını tutar (D22).
- Ekran bildirimini River işiyle yollamak: işi `worker` çalıştırır, tarayıcının açık bağlantısı ise `api` sürecindedir. Sayaçları `api` okur (D26).
