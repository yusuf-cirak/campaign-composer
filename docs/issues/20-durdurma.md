# 20: Gönderimi durdurma ve bitirme

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Durdurma ve bitiş), §7, §8; D44, D48, D51

## Ne yapılacak

Metni herkeste reddedilen kampanyanın kanalı kendiliğinden durur. Pazarlamacı süren gönderimi kendisi de durdurabilir, sonra sürdürür veya bitirir.

## Önce bitmesi gerekenler

- [12: Provider hataları ve tekrar deneme](12-provider-hatalari.md)
- [14: Gönderimi canlı izleme](14-canli-takip.md)

## Dikkat

- Durdurmak, provider'a verilmiş mesajı geri almaz; ekran bunu söyler.

## Kabul kriterleri

- [ ] Bir batch'in tamamı içerik nedeniyle reddedilince yalnızca o kampanyanın o kanalı durur
- [ ] Batch'te tek bir teslim varsa veya herkes adres hatası aldıysa kanal durmaz
- [ ] Durdurulan kampanya tur almaz; diğer kampanyalar ve diğer kanal sürer
- [ ] Devam edildikten sonra aynı neden kanalı yeniden durdurmaz, farklı neden durdurur
- [ ] Bitirilince kalanlar nedeniyle birlikte `skipped` olur ve kampanya tamamlanır
- [ ] 100.000 bekleyeni olan kanal bitirilirken diğer kampanyaların gönderimi durmaz; bitirme yarıda öldürülünce kaldığı yerden sürer
- [ ] 24 saat karar verilmeyen kanal kendiliğinden biter; kalan süre ekranda görünür
- [ ] Durdurulan süre, 24 saatlik gönderim süresinden sayılmaz
- [ ] Eşzamanlı Devam et ve Bitir isteklerinden yalnızca biri başarılı olur
- [ ] Geç gelen eski Devam et isteği yeni bir durdurmayı kaldırmaz
- [ ] Yoldaki istek sırasında durdurulunca sonuçlar yine doğru yazılır
- [ ] Durdur, Devam et ve Bitir onay ister; Bitir kaç kişiye gönderilmeyeceğini yazar
- [ ] Durdurulmuş kanalı olan kampanya geçmiş listesinin başında "Karar bekliyor" olarak görünür
- [ ] Telefonda hangi kanalın karar beklediği kaydırmadan görünür; kanal satırına dokununca karar düğmeleri görünür olur
- [ ] Karar kutusu durdurulan kanalın kartındadır; onay pencerelerinde odak **Vazgeç** düğmesinde başlar
- [ ] Başka kimliğin kampanyası durdurulamaz, 404 döner
