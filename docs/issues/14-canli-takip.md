# 14: Gönderimi canlı izleme

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §7; D17, D26

## Ne yapılacak

Pazarlamacı başlattığı kampanyanın hedef, gönderilen, bekleyen, atlanan ve başarısız sayılarını canlı görür. Duraklayan kanalın nedenini ve ne zaman devam edeceğini okur.

## Önce bitmesi gerekenler

- [11: Gönderim sırasında değişen izinler](11-izin-degisimi.md)
- [12: Provider hataları ve Retry-After](12-provider-hatalari.md)

## Dikkat

- Sayılar her zaman DB'den okunur; worker'dan `api`'ye bildirim yoktur.

## Kabul kriterleri

- [ ] 3.000 SMS ve 5.000 email'lik kampanyada sayılar yenileme yapmadan ilerler
- [ ] Ekrandaki son sayılar DB ile aynıdır
- [ ] Sekme yenilenince veya bağlantı kopunca güncel sayılar görünür
- [ ] Sayılar en geç 2 saniyede güncellenir
- [ ] Atlanan ve başarısız sayıları nedenlerine göre ayrılır
- [ ] 429'da kanalın durduğu ve kalan süre görünür
- [ ] Aynı kampanyayı 5 sekme izlerken DB'ye saniyede en fazla 1 sayaç sorgusu gider
