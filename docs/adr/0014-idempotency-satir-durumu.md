# Idempotency key satırın ID'sidir, cache kullanılmaz

Tekrarlanan istek ikinci AI ücretine veya ikinci kampanyaya yol açmamalı, yeni bir niyet ise engellenmemelidir. Ekranın ürettiği UUIDv7 satırın ID'si olur ve kararı satırın durumu verir.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D40.

## Elenen seçenekler

- Key'i cache'te tutmak: kayıt yazılıp key kaybolabilir. Cache silinirse aynı istek yeniden AI'a gider ve para yakar.
- Her katmana ayrı key tablosu: aynı bilgiyi iki yerde tutar. Satırın durumu zaten yeterlidir.
- ID'yi backend'in üretip key'i ayrı kolonda tutması: ikinci bir unique key gerekir. Cevap kaybolursa ekran hangi kampanyayı açacağını da bilemez.
- Key'i tıklama başına üretmek: çift tıklama iki farklı key yollar ve koruma çalışmaz.
- Üretim sürerken yalnızca ilgili kartı kilitlemek: kitle talimatı metinleri de etkileyebilir ve başlatma yine kapalı kalmalıdır.

## Ekranın ID üretmesinin riski

Kullanıcı bir ID'yi kendisi seçebilir. Bu yüzden backend UUIDv7 biçimini doğrular, çakışmada satırın sahibini kontrol eder ve ID içindeki zamana güvenmez. ID yetki vermez; başkasının kampanyası yine 404 döner.
