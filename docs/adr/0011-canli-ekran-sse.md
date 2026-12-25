# Canlı ekran SSE kullanır

Akış yalnızca sunucudan ekranadır. SSE bunu normal HTTP üzerinden yapar ve kopunca tarayıcı kendisi bağlanır.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D26.

## Elenen seçenekler

- WebSocket. Çift yönlü iletişime ihtiyaç yoktur; ayrı paket ister ve yeniden bağlanmayı bizim yazmamız gerekir.
