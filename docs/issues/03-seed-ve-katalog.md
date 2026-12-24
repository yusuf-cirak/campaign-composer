# 03: 10.000 müşteri ve hazır kitleler

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §3, §4 (Katalog), §10; D1, D2, D25

## Ne yapılacak

İlk açılışta 10.000 müşteri ve davranışları yüklenir. Örnek isteklerin seçeceği kitleler belgelenen büyüklükte hazır bulunur.

## Önce bitmesi gerekenler

- [02: Proje iskeleti tek komutla açılır](02-proje-iskeleti.md)

## Dikkat

- Seed, prompt ve doğrulama aynı kataloğu kullanır.
- Olaylar pencere sınırından en az 7 gün uzağa yerleştirilir.

## Kabul kriterleri

- [ ] İki ayrı kurulumda aynı müşteriler oluşur
- [ ] Yeniden başlatma seed'i tekrar yüklemez
- [ ] D25'teki bütün kitle sayıları doğrudan SQL ile tam olarak doğrulanır
- [ ] Saat 7 gün ileri alındığında kitle sayıları değişmez
- [ ] Metin ve sayı değerlerinden tam olarak birinin dolu olması DB tarafından zorlanır
- [ ] Seed'de ismi boş, tek kanala izinli ve hiç izni olmayan müşteriler vardır
