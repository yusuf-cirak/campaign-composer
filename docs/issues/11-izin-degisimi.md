# 11: Gönderim sırasında değişen izinler

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Son kontrol), §10; D5, D15, D25, D56

## Ne yapılacak

Kampanya sürerken iznini kapatan veya kurala artık uymayan müşteriye mesaj gitmez. Bir worker izinleri rastgele değiştirerek bunu sürekli sınar.

## Önce bitmesi gerekenler

- [10: Mesajları limite uyarak gönderme](10-gonderim.md)

## Dikkat

- İzin değiştirici, değişikliği 2 dakika sonra geri alır; aksi halde hazır kitleler bozulur.

## Kabul kriterleri

- [ ] Son izin kontrolü kaldırılınca bir test düşer; testin adı buraya yazılır (D62)
- [ ] Hazırlamadan sonra izni kapanan müşteri `skipped` olur ve provider ona ait istek almaz
- [ ] Tekrar denemesini beklerken izni kapanan müşteriye de mesaj gitmez
- [ ] Başlatmadan sonra alışveriş yapan müşteri sepet hatırlatması almaz
- [ ] Bir kanalın izninin kapanması diğer kanalı etkilemez
- [ ] İzin değiştirici ayarla kapanır; birden çok worker'da tek kopya çalışır
- [ ] Yeniden başlatmadan sonra da değişiklikler geri alınır
- [ ] İzin değiştirici izni kapattıktan sonra başka bir yazma `updated_at` değerini yenilerse geri alma işi izni açmaz
- [ ] 1 saat hızlandırılmış çalışmada izin oranı başlangıçtan en fazla %3 sapar
