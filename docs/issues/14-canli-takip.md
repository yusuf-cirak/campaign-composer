# 14: Gönderimi canlı izleme

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §7; D17, D26, D43, D44, D49, D51, D52

## Ne yapılacak

Pazarlamacı başlattığı kampanyanın hedef, teslim edilen, sonuç bekleyen, tekrar denenecek, bekleyen, atlanan, başarısız ve doğrulanamayan sayılarını canlı görür. Bekleyen kanalın nedenini ve ne zaman devam edeceğini okur.

## Önce bitmesi gerekenler

- [11: Gönderim sırasında değişen izinler](11-izin-degisimi.md)
- [12: Provider hataları ve tekrar deneme](12-provider-hatalari.md)

## Dikkat

- Sayılar her zaman DB'den okunur; worker'dan `api`'ye bildirim yoktur.

## Kabul kriterleri

- [ ] 3.000 SMS ve 5.000 email'lik kampanyada sayılar yenileme yapmadan ilerler
- [ ] Ekrandaki son sayılar DB ile aynıdır
- [ ] Sekme yenilenince veya bağlantı kopunca güncel sayılar görünür
- [ ] Yoldaki eski API yanıtı, canlı bağlantıdan gelen yeni sayıları ezmez
- [ ] Bir sekmede iptal edilen kanal, diğer görünür sekmede en geç 2 saniyede iptal edilmiş görünür
- [ ] Üç başarısız bağlantı denemesinden sonra sayılar API'den güncellenir; susan bağlantı 35 saniyede yenilenir
- [ ] Tarayıcıda 8 kampanya sekmesi açıkken (biri görünür) **İptal et** çalışır (elle denenir, D62)
- [ ] Sayılar en geç 2 saniyede güncellenir
- [ ] "Sonuç bekleniyor" ile "Teslim edildi" ayrı görünür
- [ ] Hazırlama bitince durum sayılarının toplamı her an hedefe eşittir; `sending` ve `unknown` satırlar "Sonuç bekleniyor" sayısındadır
- [ ] Durumlar renkler kapalıyken de ayrılır
- [ ] Tamamlanmış kampanyada sonuç bekleyenler yazılır ve sayılar güncellenmeye devam eder
- [ ] Atlanan ve başarısız sayıları nedenlerine göre ayrılır
- [ ] 429'da kanalın durduğu ve kalan süre görünür
- [ ] Aynı kampanyayı 5 sekme izlerken DB'ye saniyede en fazla 1 sayaç sorgusu gider
- [ ] SMS ve email sayıları ayrı görünür; kampanya ancak seçili bütün kanallar tamamlanınca "Tamamlandı" olur
- [ ] Her kanalın durumu, çubuğu ve sayıları kendi kartındadır; 360 px genişlikte yatay taşma olmaz
- [ ] Postgres 10 saniyeden uzun kapalı kalınca ekran bağlantının koptuğunu yazar, geri gelince sayılar kendiliğinden güncellenir
- [ ] Okumayan istemcinin akışı kapanır ve diğer izleyicileri yavaşlatmaz
- [ ] Bir kimliğin 21. akışı 429 alır
- [ ] Farklı kişi sayısı başlıkta görünür ve gönderim sürerken değişmez
