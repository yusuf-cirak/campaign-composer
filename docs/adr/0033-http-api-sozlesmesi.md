# HTTP API ve SSE sözleşmesi

Ekranla konuşulan API'nin tekrar, akış ve sınır kuralları. SSE'nin neden seçildiği [ADR 0011](0011-canli-ekran-sse.md), ekranın bağlantı davranışı [ADR 0025](0025-canli-veri.md) dosyasındadır.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D60, D27 ve D40.

## Elenen seçenekler

- **Tekrar dene'de `runs` değerini sıfırlamak (önceki karar):** Bozuk yanıt Valkey'de bir saat daha durduğu için iş onu yeniden okur ve AI çağrılmadan aynı hata gelirdi. Ayrıca eski çalıştırma yeniyle aynı numarayı taşır ve geç gelen sonucu kabul edilebilirdi.
- **Tekrar dene'de Valkey kaydını silmek:** Valkey kapalıysa silinemez ve Postgres ile aynı transaction'a giremez.
- **Aynı key'e üretim sürerken 409 dönmek (önceki karar):** Yanıtı kaybolan istek başarılı olduğu halde hata görünürdü; ekran bu hatayı özel olarak yutmak zorundaydı.
- **Postgres okunamazken yalnızca `ping` yollamak:** Ekran eski sayıları canlı gösterirdi.
- **İstek limitini bütün isteklere uygulamak:** Bağlantısı kopan ekran dakikada 12 kez durum sorar ve dakikada 10 sınırına takılırdı.
- **Cookie'yi yalnızca kampanya oluştururken vermek:** İlk yanıt kaybolursa tekrar eden istek yeni kimlik alır ve pazarlamacı kendi kampanyasını göremezdi.
- **İzinli `Origin` adresini ayara yazmak:** `localhost` yerine `127.0.0.1` açan herkes 403 alırdı.
- **OpenAPI:** Tek istemci vardır. Şema, spec ve Zod'un yanında üçüncü kopya olurdu.
- **201 ve 202:** Ekran ayrımı kullanmaz; aynı key ile tekrarlanan istekte 201 yanlış olurdu.

## Dayanaklar

27 Aralık 2026. Hiçbiri çalıştırılmadı.

- Tekrar dene hatası spec §5'teki adımlar izlenerek bulundu.
- Fiber v3.8.0'ın SSE kaynağı okundu: `WriteTimeout` akışın tamamına değil, her yazmaya ayrı süre verir. Kendi sinyali yorum satırıdır ve kapatılabilir.
