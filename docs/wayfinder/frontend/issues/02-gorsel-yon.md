# Görsel yön ve tema

Type: grilling
Status: resolved

## Question

Uygulama nasıl görünecek ve hangi temaları destekleyecek?

- Hazır shadcn görünümünden ayrışmayı sağlayacak ana fikir.
- Renk, yazı tipi (Türkçe karakterler tam olmalı), yoğunluk ve hareket.
- Açık tema, koyu tema veya ikisi.
- Yalnızca renge dayanmadan ayrılması gereken durumlar: kabul, teslim, atlanan, başarısız, doğrulanamayan, durduruldu.

## Answer

Kural D49'da, elenen yönler ve yazı tipleri [ADR 0019](../../../adr/0019-gorsel-yon-sayim.md) içindedir. Karşılaştırma sayfası (yalnızca kullanıcı açabilir): https://claude.ai/artifact/KSqKyjkYa6rvutoCVKRcJK. Sayfada ana düğme petroldür; sonradan koyu yazı rengine çevrildi.

### Renkler

| Ad | Değer | Nerede |
|---|---|---|
| Zemin | `#ffffff` | Sayfa |
| Panel | `#eef2ee` | Kart ve gruplar |
| Yazı | `#16211f` | Metin, düğmeler, durdurma şeridi |
| İkincil yazı | `#535b59` | Açıklamalar, atlanan |
| Petrol | `#0b5a5e` | Teslim; çizgili hali sonuç bekleyen |
| Kırmızı | `#b3261e` | Başarısız ve form hatası |
| Hardal | `#8a5a00` | Doğrulanamayan |

Zemin ve panel üzerinde hesaplanan en düşük kontrast 5,2:1'dir (hardal, panel üzerinde). **Bitir** kırmızı olmaz; farkını onay penceresi ve yazısı anlatır. SMS ve email simge ve adla ayrılır.

### Durum işaretleri

| Durum | Ekrandaki ad | Şekil | Çubuktaki dolgu |
|---|---|---|---|
| Teslim (`delivered`) | Teslim edildi | Dolu daire, çift tik | Düz |
| Sonuç bekleyen (`provider_sent`, `sending`, `unknown`) | Sonuç bekleniyor | Boş daire, tek tik | Çapraz çizgili |
| Bekleyen (`pending`) | Gönderilecek | Boş daire | Açık gri |
| Tekrar (`pending`, `retry`) | Tekrar denenecek | Dönen ok | Yatay çizgili |
| Atlanan (`skipped`) | Atlandı | Kesik çizgili daire, eksi | Boş, çerçeveli |
| Başarısız (`failed`) | Başarısız | Dolu sekizgen, çarpı | Dikey çizgili |
| Doğrulanamayan (`unconfirmed`) | Doğrulanamadı | Baklava, soru işareti | Noktalı |
| Durdurulan kanal (`paused`) | Durduruldu | Çift dikey çubuk, kanalın üstünde şerit | Yok |

- Tek ve çift tik WhatsApp'taki anlamını korur.
- Durdurma sayı satırı olsaydı aynı kişiler iki kez sayılırdı.
- İşaretler renkler kapatılarak ekranda denendi ve ayrıldı.

### Yazı tipi

- Geologica, tek aile. Sayılarda `tabular-nums` açıktır.
- Paket: `@fontsource-variable/geologica` 6.0.0, OFL. `latin` ve `latin-ext` dosyaları birlikte gerekir, toplam 45 KB: `ı` birincide, `ğ`, `ş`, `İ` ve `₺` ikincidedir.
- `<html lang="tr">` yazılır; `fi` birleşince `i`'nin noktası korunur.

### Yoğunluk ve hareket

- Yoğunluk orta: bir kanalın bütün sayıları tek bakışta görünür, metin alanları rahat kalır.
- Çubuğun parçaları yeni yerine 300 ms'de kayar, rakam doğrudan değişir.
- AI metni geldikçe küçük adımlarla yazılır (D50 ile değişti).
- Pencere ve düğme geçişleri 150-200 ms'dir. Sayfa açılışında animasyon yoktur.
- `prefers-reduced-motion` açıksa hepsi anında değişir.
- Bunlar CSS ile yapılabilir; hareket kütüphanesi kararı "Kütüphaneler, form ve state" ticket'ındadır.

### Yoldaki gönderimler

`sending` ve `unknown` satırlar `provider_sent` ile birlikte "Sonuç bekleniyor" sayısına girer. Satırın açıklaması: "Yola çıktı, ulaştığı henüz belli değil." Eşleme spec §7'dedir. `queued` sırasında çubuk boştur ve "Alıcılar hazırlanıyor" yazar.
