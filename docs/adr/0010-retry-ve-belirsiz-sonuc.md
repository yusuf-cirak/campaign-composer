# Belirsiz sonuç cache'e değil provider'a sorulur

Retry davranışı hata türüne göre değişir. Mesajın gidip gitmediği bilinmiyorsa önce kendi kaydımıza, sonra provider'a bakılır.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D21, D22.

## Değerlendirilip eklenmeyenler ve sonuçları

- Provider kesintisini deneme hakkı yakmadan beklemek: eklenmedi. Uzun kesintide kişiler 5 denemeyi tüketip `failed` olabilir.
- Mesaja 24 saatlik son kullanma süresi: eklenmedi. Kanal uzun süre duraklarsa mesaj geç gidebilir.
- Art arda gelen 400 yanıtlarında kanalı durdurmak: eklenmedi. Bozuk istek üretirsek birçok kişi `failed` olabilir.

## Elenen seçenekler

- Tekrar göndermemek için cache. İlk kontrolü `deliveries` zaten yapar.
  - Provider mesajı alıp worker sonucu yazamadan ölürse sonuç cache'e de yazılmamıştır. Cevabı yalnızca provider bilir.
  - Cache silinirse gitmiş mesaj "gitmedi" görünür.
  - Hız kazandırmaz, çünkü kontrol 100 mesajda bir sorgudur.
