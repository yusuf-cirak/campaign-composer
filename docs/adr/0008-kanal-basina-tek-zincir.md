# Kanal başına tek gönderim zinciri vardır

Her kanalın sonuçlarını aynı anda tek bir River işi yazar. 100 kişilik yer, bekleyeni olan kampanyalar arasında eşit paylaşılır.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D19.

## Elenen seçenekler

- Kampanya başına zincir: 10 kişilik 10 kampanya 10 sıra harcar.
- Hiç kapanmayan döngü: zaman aşımına takılır ve worker'ın düzgün kapanmasını zorlaştırır.
- Sayaçları ayrı River işiyle artırmak: iş iki kez çalışırsa sayaç iki kez artar.
- Sırayı kampanyaya göre değil geliş zamanına göre vermek: bir milyon kişilik kampanya kanalı yaklaşık 3 saat tutar.
- Birkaç batch'in sonucunu bellekte biriktirip yazmak: 10 batch biriktirip çökülürse 100 yerine 1.000 kişi "belki gitti" durumuna düşer. Azalttığı yük zaten küçüktür. `sending` yazımı da ertelenemez, yoksa çökmeden sonra mesajın gitmiş olabileceği bilinemez.

## Ölçüm

Postgres 17, 1 milyon satır, tek bağlantı, 10-15 saniyelik tek çalıştırma, başka yük yok. Süreye `sending`, sonuç ve sayaç yazımı dahildir; eşit paylı seçim ve izin sorgusu dahil değildir.

| Yazma | Süre | Kapasite |
|---|---|---|
| 100 kişi birlikte | 100 mesaj için 6,9 ms | yaklaşık 14.500 mesaj/sn |
| Tek tek | 1 mesaj için 5,4 ms | yaklaşık 186 mesaj/sn |

Limit nedeniyle kanal başına saniyede yaklaşık bir batch yazılır. İki kanal birlikte saniyede yaklaşık 14 ms yazma eder.
