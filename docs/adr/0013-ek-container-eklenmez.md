# Migration ve gözlemlenebilirlik için servis sayısı artırılmaz

Migration, `api` ve `worker` açılırken bir kilit altında çalışır. İzler, metrikler ve loglar tek container'a gider.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D32, D33. Senaryo modunun iki servisi bu kararla çelişmez; nedeni [ADR 0036](0036-senaryo-modu.md)'dadır.

## Elenen seçenekler

- Ayrı bir migration container'ı: aynı işi `api` ve `worker` açılırken kilit altında yapabildiği için ek servis gerekmez.
- Jaeger: metrik saklamaz ve dashboard sunmaz.
- SigNoz: beş container başlatır.
- OpenObserve: tek container'dır, ancak dashboard'un açılışta dosyadan yüklenebildiği doğrulanamadı.
