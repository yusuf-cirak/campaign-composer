# SSE istemcisi ve sahte akış araştırması

Type: research
Status: resolved

## Question

Canlı veri kararından önce resmi dokümanlarla doğrulanacaklar:

- Tarayıcının `EventSource` davranışı: yeniden bağlanma, `Last-Event-ID`, 200 dışı yanıt, sekme başına bağlantı sınırı.
- TanStack Query'de canlı veriyi cache'e yazmanın önerilen yolları.
- Sahte API yanıtları için MSW: SSE desteği, sürümü, yeniden bağlanma ve hata senaryoları. Alternatifi nedir?

## Answer

Ayrıntı ve kaynaklar: `research/frontend-sse` branch'i, `docs/wayfinder/frontend/research/sse.md` (`git show research/frontend-sse:docs/wayfinder/frontend/research/sse.md`). "Ölçüldü" yazanlar yerel Chrome 159 ve HTTP/1.1 ile denendi.

- **Yeniden bağlanma:** `EventSource` kopan akışa kendisi bağlanır. 200 dışı yanıt, yanlış içerik tipi veya 204 onu kalıcı kapatır; yeniden bağlanırken gelen tek bir 502 yeter (ölçüldü).
- **`Last-Event-ID`:** Yalnızca aynı nesne yeniden bağlanınca gider. Sayfa yenilenince veya yeni nesne açılınca gitmez (ölçüldü). `id` taşımayan sayaç olayları taslağın devam noktasını bozmaz.
- **Bağlantı sınırı:** HTTP/1.1'de bütün sekmeler için toplam 6'dır. 6 akış açıkken normal `fetch` sunucuya hiç ulaşmadı, 5 akışta 2 ms sürdü (ölçüldü). HTTP/2 sınırı kaldırır, ama tarayıcı bunun için TLS ister.
- **TanStack Query:** Yoldaki eski bir refetch, `setQueryData` ile yazılan yeni veriyi ezer (ölçüldü). Yazmadan önce `cancelQueries`, `structuralSharing` içinde sürüm kontrolü, ayrı query key veya ilk SSE olayında tam veri bunu önler. `streamedQuery` hâlâ deneyseldir ve bu işe uymaz.
- **MSW 3.0.13:** Tarayıcıda SSE'yi taklit eder; kopma, kalıcı hata, 503 ve gecikme çalıştı (ölçüldü). Chrome'da `Last-Event-ID` başlığını göremez, açıkken gerçek backend'e geçen isteklerde de başlık kaybolur. 6 bağlantı sınırını da gizler.
- **Doğrulanmadı:** Firefox, Safari, gerçek nginx arkası ve MSW'de 5 dakikadan uzun akışlar.
