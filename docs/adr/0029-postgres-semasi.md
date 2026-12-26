# Postgres şeması: UUIDv7 gönderim ID'si, elle SQL, metin durumlar

Tablo düzeninin, kolon listesinden anlaşılmayan seçimleri. Davranış tablosu ayrı karardır: [ADR 0001](0001-davranis-verisi-jsonb.md).

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D56 ve D32.

## Elenen seçenekler

- **Artan `bigint` gönderim ID'si:** Biraz daha küçüktür. Ancak Postgres sıfırlanıp provider açık kalırsa, eski 5 numaralı gönderimin geç gelen `delivered` olayı yeni 5 numaralı kişiyi teslim edilmiş yapar. UUID'de olay bilinmeyen sayılır.
- **Postgres 19:** River v0.51.3'ün [CI'ı](https://github.com/riverqueue/river/blob/v0.51.3/.github/workflows/ci.yaml) 14-18'i dener, 19'u denemez. Postgres 17'de `uuidv7()` yoktur.
- **sqlc:** Sayım, hazırlama ve son kontrol, çalışırken kurulan kural SQL'ini içerir; sqlc'ye giremez. En kritik üç sorgu dışarıda kalır ve iki yöntem oluşurdu. Kaybedilen, derleme anındaki SQL kontrolüdür; yerine her sorgu gerçek Postgres'le test edilir.
- **Postgres `ENUM`:** Değer kaldırmak tipi yeniden kurmayı gerektirir.
- **`raw_response` için JSONB:** Yarıda kesilmiş yanıt geçersiz JSON'dur, kaydedilemez ve parası ödenmiş yanıt kaybolur.
- **Foreign key kullanmamak:** 1 milyon gönderimin yazılması 27 yerine 5 saniye sürer. Bizim en büyük kampanyamız 20.000 satırdır, fark yaklaşık yarım saniyedir (hesap).
- **İzin değiştirici için geçmiş tablosu:** Yalnızca anlık izin önemlidir. Geri alma işi, `updated_at` hâlâ kendi yazdığı değerse çalışır; bu, araya giren STOP'u korumaya yeter.

## Ölçüm

27 Aralık 2026, Postgres 18.7, 1 milyon gönderim, tek çalıştırma. Kod: `research/postgres-schema` branch'i.

| Gönderim tablosu | Yazma | Toplam boyut |
|---|---|---|
| `bigint`, foreign key yok | 5,2 sn | 193 MB |
| `bigint`, foreign key var | 27,1 sn | 193 MB |
| `uuidv7()`, foreign key var | 23,4 sn | 210 MB |

1 milyon bekleyen satırda, 50 kampanya arasından sırası gelenleri bulmak ve 90 ilk gönderimi seçmek 0,4 ms'nin altında sürdü.

`CHECK`'ler, commit anında denetlenen foreign key ve STOP'un geri alınmaması aynı Postgres'te denendi, hepsi beklendiği gibi çalıştı.
