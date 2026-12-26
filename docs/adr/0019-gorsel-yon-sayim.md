# Görsel yön "Sayım" seçildi

Hazır shadcn görünümünden ayrışmak için üç yön aynı örnek gönderimle karşılaştırıldı. Seçilen yön, kitledeki her kişinin hesabını veren sayım çubuğudur. Hem hazırlıkta hem takipte işe yarayan tek yön budur.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D49.

## Elenen yönler

- **İki hat:** Koyu mor zemin, SMS ve email için ayrı renkte iki akan hat, dar yazı ve yüksek yoğunluk. Pazarlamacı zamanının çoğunu metin okuyup düzenleyerek geçirir; koyu ve sıkışık ekran bunun için yorucudur. Gücü yalnızca takipte görünür.
- **Mesajın kendisi:** Renkli yüzeylerde büyük mesajlar, düşük yoğunluk. Gönderim başlayınca metin değişmez ve fikir işlevini kaybeder.

## Elenen yazı tipleri

Google Fonts deposundaki 16 yazı tipinin dosyaları 26 Aralık 2026'da `fontTools` ile incelendi. Hepsinde ğ, ş, ı ve İ vardır. Elenme nedenleri:

| Neden | Yazı tipleri |
|---|---|
| `₺` yok | Atkinson Hyperlegible Next, Hanken Grotesk, Figtree, Instrument Sans, Red Hat Text, Rethink Sans, Golos Text |
| Eşit genişlikte rakam yok, canlı sayı titrer | Wix Madefor Text ve Display, Albert Sans, Golos Text |
| Eşit genişlikte rakam açılınca binlik nokta da genişler (`5 . 000`) | Schibsted Grotesk |

Saira ve Commissioner denetimden geçti, ama elenen yönlere aitti. Barlow Semi Condensed ve Onest'te engel bulunmadı, ekranda denenmedi.

## Elenen diğer seçenekler

- **Koyu tema veya iki tema:** İkinci temanın kodu ucuzdur, kontrolü değildir. Her renk, desen ve ekran durumu iki kez denetlenir; tema seçimi ve email önizlemesinin koyu hali ayrıca karar ister.
- **Petrol renkli ana düğme:** Başlatma penceresinde henüz hiçbir şey gitmeden "teslim" rengini gösterirdi.
- **Sayarak artan rakamlar:** Her saniye yeni veri gelirken ekranda hiç var olmamış ara değerler gösterirdi.
- **Yoldakileri "Gönderilecek" saymak:** **İptal et** penceresi, o an yolda olan kişiler için de "gönderilmeyecek" derdi.
- **Yoldakiler için ayrı sayı:** Normalde en fazla bir batch'tir; saniyede bir belirip kaybolur ve pazarlamacının yapabileceği bir şey yoktur.
- **Google Fonts sunucusu:** Ekran internete bağlı kalır ve kullanıcının IP adresi Google'a gider.
