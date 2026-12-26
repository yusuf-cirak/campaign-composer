# Kanal başına tek zincir, tur başına tek kampanya

Her kanalda aynı anda tek bir River gönderim işi çalışır. Her tur tek kampanyanın en fazla 100 kişisini gönderir, kampanyalar turları sırayla alır.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D19.

## Elenen seçenekler

- Farklı kampanyaların kişilerini aynı istekte göndermek (önceki tasarım): 10 kişilik 10 kampanya tek turda giderdi. Twilio'nun toplu isteği tek içerik aldığı için bırakıldı. Karşılığında küçük kampanyalar birer tur harcar.
- Tekrarları bütün ilk gönderimler bitince yapmak: küçük kampanyada telefon henüz açılmamıştır, bir milyon kişilik kampanyada kişi 3 saat bekler, kanal hiç boşalmazsa hiç denenmez. Toplam süre de kısalmaz, yalnızca sıra değişir.
- Tekrarları ilk gönderimlerle aynı öncelikte seçmek: sürekli hata alan 50 kişi turun yarısını alabilir.
- Tekrarlar için ayrı kolon ve ayrı istek: deneme sayısı ve `next_attempt_at` yeterlidir.
- Kampanya başına ayrı zincir: kanal limiti için zincirlerin yine ortak sıra alması gerekir, kazancı yoktur.
- Hiç kapanmayan döngü: zaman aşımına takılır ve worker'ın düzgün kapanmasını zorlaştırır.
- Sayaçları ayrı River işiyle artırmak: iş iki kez çalışırsa sayaç iki kez artar.
- Sırayı kampanyaya göre değil geliş zamanına göre vermek: bir milyon kişilik kampanya kanalı yaklaşık 3 saat tutar.
- Birkaç batch'in sonucunu bellekte biriktirip yazmak: 10 batch biriktirip çökülürse 100 yerine 1.000 kişi "belki gitti" durumuna düşer. Azalttığı yük zaten küçüktür. `sending` yazımı da ertelenemez, yoksa çökmeden sonra mesajın gitmiş olabileceği bilinemez.

## Ölçüm

Postgres 17, 1 milyon satır, tek bağlantı, 10-15 saniyelik tek çalıştırma, başka yük yok. Süreye `sending`, sonuç ve sayaç yazımı dahildir; kampanya seçimi ve izin sorgusu dahil değildir.

| Yazma | Süre | Kapasite |
|---|---|---|
| 100 kişi birlikte | 100 mesaj için 6,9 ms | yaklaşık 14.500 mesaj/sn |
| Tek tek | 1 mesaj için 5,4 ms | yaklaşık 186 mesaj/sn |

Limit nedeniyle kanal başına saniyede yaklaşık bir batch yazılır. İki kanal birlikte saniyede yaklaşık 14 ms yazma eder.
