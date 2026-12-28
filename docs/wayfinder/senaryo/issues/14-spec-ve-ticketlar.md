# Kararları belgelere ve ticket'lara yazma

Type: task
Status: claimed
Blocked by: 03, 04, 05, 06, 07, 08, 09, 10, 11, 12, 13, 15, 16, 17, 18, 19, 20

## Question

Kararlar kodlanmaya hazır hale getirilir:

- `DECISIONS.md`, ADR'lar, `docs/spec.md`, `GLOSSARY.md`, `CLAUDE.md` ve `docs/design/backend.md` birbiriyle çelişmez.
- `docs/issues/` altına 24'ten başlayan ticket'lar açılır. Her senaryonun sözü bir kabul kriteridir. Bulunan sistem hataları ayrı ticket olur.
- `README.md` için senaryo modunun anlatımı ve güvenlik uyarısı bir ticket'a yazılır.
- Akış haritası (özel artifact) güncellenir.

Unutulmaması gerekenler:

- D31 iki yeni servisi içerir; ADR 0013 ile ilişkisi yazılır. `README.md`, soket bağlanamadığında `docker compose up` için gereken komutu verir.
- D19'daki çökme süresi cümlesi düzeltilir ("Senaryo listesi ve sözleri").
