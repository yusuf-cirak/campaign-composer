# Canlı veri tek bağlantıdan gelir

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D52. Ölçümler: [SSE araştırması](../wayfinder/frontend/issues/04-sse-arastirmasi.md).

## Elenen seçenekler

- **Durumu API'den, metni bağlantıdan almak:** İki kaynak yarışır. Önce başlamış bir API isteği, bağlantıdan gelen yeni veriyi ezdi (ölçüldü).
- **Sekmeler arasında `BroadcastChannel`:** Yalnızca aynı tarayıcıdaki sekmelerin yaptığını taşır. Sistemin kanalı iptal etmesi için canlı bağlantı yine gerekir.
- **Taslağı da Query cache'inde tutmak:** Her metin parçası kampanyayı izleyen bütün bileşenleri uyarırdı. TanStack'in `streamedQuery` özelliği deneyseldir ve sürekli açık akışa uymaz.
- **Ayrı bir store:** Yeni kütüphane ve Query'nin yanında ikinci kaynak demektir.
- **Yalnızca tarayıcının yeniden bağlanmasına güvenmek:** Tek bir 502 yanıtı `EventSource`'u kalıcı kapattı (ölçüldü).
- **HTTP/2:** 6 bağlantı sınırını kaldırır. Tarayıcı bunun için TLS ister, `docker compose up` yerel sertifika gerektirirdi.
- **`SharedWorker`:** Bağlantı kampanya başınadır; farklı kampanyalar yine ayrı bağlantı isterdi.
- **Yarım metni soluk bırakmak:** AI yeniden çağrılınca eski metin geçersizdir, geçerli sanılabilirdi.
- **Metni ekran okuyucuya cümle cümle okutmak:** Uzun email'de kullanıcının başka iş yapmasını engellerdi.
