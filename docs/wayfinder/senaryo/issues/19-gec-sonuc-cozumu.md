# Geç gelen iş sonucunun AI üretimini bozması

Type: grilling
Status: open

## Question

Eski worker'ın geç yazdığı hata, süren AI üretimini "yarıda kaldı" diye bitiriyor ve ödenmiş yanıt atılıyor. Ne yapılsın?

Kanıt ve bütün seçenekler: [Eski worker'ın geç yazdığı sonuç](15-gec-sonuc.md). Seçeneklerin hiçbiri denenmedi.

- **AI üretimini dayanıklı yapmak (öneri):** Hak kalmamış ama son çağrı yeniyse üretim bitirilmez; sahipsiz üretim kontrolü de yaşa bakar. Görülen tek kalıcı zararı kapatır ve River'a dokunmaz. Bedeli: gerçekten çöken üretimin bittiği birkaç dakika geç anlaşılır. D27 değişir.
- **Kabul edip yazmak:** Kod değişmez, nadiren bir AI yanıtı boşa gider.
- **Kökünü kapatmak:** Bütün işlerde deneme numarasını kontrol etmek, `river_job` üzerinde trigger veya River'a değişiklik önermek. Gönderim ve webhook zaten toparlandığı için kazancı az, bakımı fazladır.

Seçilen çözüm hatayı üreten denemeyle kanıtlanır.
