# 03: 10.000 müşteri ve hazır kitleler

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §3, §4 (Katalog), §10; D1, D2, D25, D32, D56

## Ne yapılacak

İlk açılışta 10.000 müşteri ve davranışları yüklenir. Örnek isteklerin seçeceği kitleler belgelenen büyüklükte hazır bulunur.

## Önce bitmesi gerekenler

- [02: Proje iskeleti tek komutla açılır](02-proje-iskeleti.md)

## Dikkat

- Seed, prompt ve doğrulama aynı kataloğu kullanır.
- Olaylar pencere sınırından en az 7 gün uzağa yerleştirilir.

## Kabul kriterleri

- [x] İki ayrı kurulumda aynı müşteriler oluşur
  - `TestSeed_SamePeopleOnEverySetup`
- [x] Yeniden başlatma seed'i tekrar yüklemez
  - `TestMigrate_KeepsExistingCustomers`
- [x] D25'teki bütün kitle sayıları doğrudan SQL ile tam olarak doğrulanır
  - `TestSeed_AudienceSizes`
- [x] Saat 7 gün ileri alındığında kitle sayıları değişmez
  - `TestSeed_AudienceSizes`
- [x] Katalogda olmayan özellik veya yanlış tipte değer içeren davranış yazılamaz
  - `TestCheckBehavior_GuardsWrites`; seed her satırı `behaviorRow` üzerinden yazar
- [x] Seed yarıda öldürülünce geriye hiç müşteri kalmaz ve sonraki açılış 10.000 müşterinin tamamını yükler
  - `TestMigrate_InterruptedSeedLeavesNothing`
- [x] Her müşterinin iki kanal için de `customer_consents` satırı vardır
  - `TestSeed_CoversSpecialCustomers`
- [x] Seed'de ismi boş, tek kanala izinli ve hiç izni olmayan müşteriler vardır
  - `TestSeed_CoversSpecialCustomers`
