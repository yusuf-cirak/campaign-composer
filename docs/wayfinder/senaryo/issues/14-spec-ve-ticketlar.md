# Kararları belgelere ve ticket'lara yazma

Type: task
Status: resolved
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

## Answer

29 Aralık 2026'da yazıldı:

- **Kararlar:** D63-D67 ve [ADR 0036](../../../adr/0036-senaryo-modu.md). D19, D31, D37, D46, D59 ve D62 bunlara göre değişti.
- **Tasarım:** [spec §14](../../../spec.md), `docs/design/backend.md`, `CLAUDE.md`.
- **İş:** [32](../../../issues/32-docker-kapisi.md)'den [42](../../../issues/42-senaryo-e2e-ve-teslim.md)'ye 11 ticket. İlk ikisi (32, 33) hemen başlayabilir.
- `README.md` şimdi değişmedi, çünkü mod henüz yok; işi 42'dedir.
- Akış haritası güncellendi.

Yazarken seçilen, kullanıcıya ayrıca sorulmayan ayrıntılar: API ve `/admin` adreslerinin adları, `/scenario` sayfa adresi, koşu kimliğini ekranın üretmesi, `scenario` ve `gate` paketleri ile import kuralları.
