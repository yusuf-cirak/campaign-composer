# Yardımcı bellek olarak Valkey kullanılır

Canlı akış ve kabul kayıtları için Redis uyumlu, hızlı ve kurulumu sorunsuz bir servis gerekir. Dragonfly varsayılan Docker ayarlarıyla açılmadığı için Valkey seçildi.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D41.

## Elenen seçenekler

- Dragonfly: komutları birden çok thread'de çalıştırır ve büyük makinelerde daha hızlıdır. Ancak diske sürekli yazması (AOF) [`io_uring` ve özel bir Docker güvenlik profili](https://www.dragonflydb.io/docs/managing-dragonfly/aof) ister; bu özellik Aralık 2026'da gelmiştir. Lisansı [kaynağı açık ama kısıtlıdır](https://www.dragonflydb.io/docs/about/faq). Küçük makinede kendi ölçümlerinde de [Redis'e yakındır](https://github.com/dragonflydb/dragonfly).
- Dragonfly'ı AOF olmadan kullanmak: kayıtlar en sık dakikada bir diske yazılır, yani bir dakikalık kayıt kaybolabilir.
- Redis: aynı işi görürdü. Valkey aynı protokolü BSD lisansıyla sunar.
- Valkey'de `appendfsync always`: her yazma diski bekler. Kalan 1 saniyelik açığı zaten provider sorgusu kapatır.

## Deneme

Windows 11, Docker Desktop, varsayılan Docker güvenlik ayarları, 25 Aralık 2026.

| | Valkey 9.2.2 | Dragonfly 2.2.1 |
|---|---|---|
| AOF açık başlatma | Çalıştı | Kapandı: `--aof needs io_uring` |
| Stream yazma, okuma, bekleyerek okuma | Çalıştı | Denenemedi |
| `kill -9` ve yeniden açılış | Veri yerinde | Denenemedi |

Süreç öldürme denendi, gerçek elektrik kesintisi denenmedi. Hız karşılaştırılmadı, çünkü yükümüz saniyede birkaç yazmadır.

## Yeniden değerlendirilir

Yük tek thread'i zorlarsa. İkisi de aynı protokolü konuştuğu için kod büyük ölçüde aynı kalır.
