# Durumu olan dört nesne vardır, kopya tablo ve durum olayı yoktur

Modular monolith'ten vazgeçilince (D38) ondan kalan iki parça gereksizleşti: başlatmada kampanyayı kopyalayan `jobs` tablosu ve modüller arası durum olayları. Nesneler, ekranların takip ettiği şeylere göre belirlendi.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D54.

## Elenen seçenekler

- **`jobs` tablosunda kopya:** Kampanya `queued` olduktan sonra değişmediği için kopya hep aynı kalır. Koruduğu tek şey, `status = 'ready'` koşulu unutulan bir düzenlemedir; onu tek kayıt metodu ve test karşılar.
- **Durum olayları (`campaign.launched`, `delivery.expanded`, `delivery.completed`, `delivery.failed`):** Ayrı iş gecikirse mesajlar giderken ekranda "Alıcılar hazırlanıyor" yazar.
- **Geçiş kuralını SQL'de de yazmak:** Biri değişip öbürü unutulursa kural sessizce ayrışır.
- **Geçiş kuralını Postgres trigger'ına koymak:** Kural koddan görünmez ve testi zorlaşır.
- **Alanları açık struct:** Her yerden durum atanabilir, iptal nedeni dolu bir `sending` kanal yazılabilir.
- **Her durum için ayrı Go tipi:** En sıkısıdır, ama Go bütün durumların ele alındığını derlemede denetlemez ve kod uzar.
- **Bütün gönderimleri nesne olarak yüklemek:** İptalde binlerce kişi, hepsi aynı sonucu alacakken Go'ya taşınır.
- **Kurala uymayan metni reddetmek:** Pazarlamacı düzelteceği metni göremez (D10).
- **Yanlış indirimde başlatmayı kapatmak:** Metnin içeriğine pazarlamacı karar verir; ekran uyarır.

## Bedeli

Son kanalı kapatan iş `campaigns` satırına da yazar; iki kanal aynı anda biterse kilit gerekir ([ADR 0028](0028-kilit-sirasi.md)). Veritabanından okurken nesneyi kuran ek bir fonksiyon yazılır.
