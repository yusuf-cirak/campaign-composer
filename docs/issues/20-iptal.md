# 20: Gönderimi iptal etme

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Kilitler, İptal ve bitiş), §7, §8; D44, D48, D51, D55

## Ne yapılacak

Pazarlamacı süren gönderimin bir kanalını geri alınamaz biçimde iptal eder. Metni herkeste reddedilen kanalı sistem kendisi iptal eder.

## Önce bitmesi gerekenler

- [12: Provider hataları ve tekrar deneme](12-provider-hatalari.md)
- [14: Gönderimi canlı izleme](14-canli-takip.md)

## Dikkat

- İptal, provider'a verilmiş mesajı geri almaz; ekran bunu söyler.
- Ekran tarafı [23](23-web-yeni-sozlesme.md)'te sahte API ile bitmiştir; burada gerçek backend'e bağlanır.

## Kabul kriterleri

- [ ] İptal edilince kalanlar `skipped` (`cancelled`), kanal `cancelled` olur; diğer kanal ve diğer kampanyalar sürer
- [ ] İki kanal da kapanınca kampanya `completed` olur
- [ ] İptal yanıtı döndükten sonra o kanal için yeni batch ayrılmaz
- [ ] Yoldaki istek sırasında iptal edilince sonuçlar yine doğru yazılır
- [ ] Yoldaki istek 429, 503 veya timeout alırken iptal edilince kimse `pending` kalmaz ve kanal kapanır
- [ ] Kanalda hiç teslim yokken bir batch'in tamamı içerik nedeniyle reddedilince yalnızca o kampanyanın o kanalı iptal edilir
- [ ] Kanalda tek bir teslim varsa veya herkes adres hatası aldıysa sistem iptal etmez
- [ ] Reddedilen batch son batch ise kanal iptal edilmez, `completed` olur
- [ ] 100.000 bekleyeni olan kanal iptal edilirken diğer kampanyaların gönderimi durmaz; iptal işi yarıda öldürülünce kaldığı yerden sürer
- [ ] İki sekmeden aynı anda gelen iptal isteklerinin ikisi de güncel durumu döner, kanal bir kez iptal edilir
- [ ] Tamamlanmış kanala gelen iptal 409 alır
- [ ] **İptal et** onay ister; pencere kaç kişiye gönderilmeyeceğini ve geri alınamayacağını yazar, odak **Vazgeç** düğmesinde başlar
- [ ] İptal edilen kanalın nedeni ekranda görünür
- [ ] Bir sekmede iptal edilen kanal, diğer görünür sekmede en geç 2 saniyede iptal edilmiş görünür
- [ ] Tarayıcıda 8 kampanya sekmesi açıkken (biri görünür) **İptal et** çalışır (elle denenir, D62)
- [ ] Başka kimliğin kampanyası iptal edilemez, 404 döner
