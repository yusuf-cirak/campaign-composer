# 11: Gönderim sırasında değişen izinler

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Son kontrol), §10; D5, D15, D25, D56

## Ne yapılacak

Kampanya sürerken iznini kapatan veya kurala artık uymayan müşteriye mesaj gitmez. Bir worker izinleri rastgele değiştirerek bunu sürekli sınar.

## Önce bitmesi gerekenler

- [10: Mesajları limite uyarak gönderme](10-gonderim.md)

## Dikkat

- İzin değiştirici, değişikliği 2 dakika sonra geri alır; aksi halde hazır kitleler bozulur.

## Kabul kriterleri

- [x] Son izin kontrolü kaldırılınca bir test düşer; testin adı buraya yazılır (D62)
  - `TestSend_LastCheckSkipsWhoeverChanged` (izin koşulu kaldırılıp denendi, 2026-12-27)
- [x] Hazırlamadan sonra izni kapanan müşteri `skipped` olur ve provider ona ait istek almaz
  - `TestSend_ConsentClosedAfterThePreparationStopsOneChannel`
- [x] Tekrar denemesini beklerken izni kapanan müşteriye de mesaj gitmez
  - `TestSend_ConsentClosedAfterThePreparationStopsOneChannel`
- [x] Başlatmadan sonra alışveriş yapan müşteri sepet hatırlatması almaz
  - `TestSend_ConsentClosedAfterThePreparationStopsOneChannel`
- [x] Bir kanalın izninin kapanması diğer kanalı etkilemez
  - `TestSend_ConsentClosedAfterThePreparationStopsOneChannel`
- [x] İzin değiştirici ayarla kapanır; birden çok worker'da tek kopya çalışır
  - `TestToggler_OneCopyWorksAndARestartStillReverts`: 3 worker
- [x] Yeniden başlatmadan sonra da değişiklikler geri alınır
  - `TestToggler_OneCopyWorksAndARestartStillReverts`
- [x] İzin değiştirici izni kapattıktan sonra başka bir yazma `updated_at` değerini yenilerse geri alma işi izni açmaz
  - `TestToggler_LaterWriteWins`
- [x] 1 saat hızlandırılmış çalışmada izin oranı başlangıçtan en fazla %3 sapar
  - `TestToggler_AnHourKeepsTheShareOfConsents`: en çok %0,8

## Comments

- Geri alınmayı bekleyen izin yeniden seçilmez. İki kez çevrilseydi yalnızca son değişiklik geri alınabilir, izin kalıcı olarak yanlış kalırdı.
