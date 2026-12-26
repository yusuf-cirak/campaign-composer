# Takip ekranında her kanalın kendi kartı vardır

Yerleşimler aynı örnek kampanyayla ve sekiz durumla, tarayıcıda çalışan taslaklarla karşılaştırıldı.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D51.

## Elenen yerleşimler

- **Tablo (satırda durum, sütunda kanal):** İki kanalı karşılaştırmak en kolay burada. Karar kutusu tablonun üstünde, kanalından ayrı kalır. 360 px genişlikte çubuk okunamayacak kadar küçülür.
- **Sonuçlar (ulaşanlar, sürenler, gitmeyenler):** "Kaçı ulaştı?" sorusunu en hızlı yanıtlar. Bir kanalın sayıları üç gruba dağılır, telefonda çoğu durumda en uzun sayfadır.

Aşağıdaki durdurma ve karar kutusu sonradan tek **İptal et** düğmesine indi (D44); yerleşim kararı aynı kaldı.

## Telefonda durdurulan kanalı göstermek için elenenler

- **Durdurulan kartı üste taşımak:** Sistem kanalı kendisi durdurabilir. Kartlar okurken yer değiştirir, pazarlamacı yanlış kanalın düğmesine basabilirdi.
- **Kaydırınca kaybolan özet:** Aşağıdaki kartı okurken diğer kanalın durduğu görülmezdi.
