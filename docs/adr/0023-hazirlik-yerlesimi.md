# Hazırlık ekranı canlı yazım ve üç adımdır

Yerleşimler aynı örnek kampanyayla, tarayıcıda çalışan taslaklarla karşılaştırıldı.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D50.

## Elenen yerleşimler

- **Masa (tek sayfa):** Kitle üstte, SMS ve email altında yan yana. Adımlı yerleşim bundan çıktı. 1366×768 ekranda email'in gövdesi alt çubuğun altında kalıyor, telefonda sayfa yaklaşık 3,5 ekran sürüyordu.
- **Odak:** Solda bölüm listesi, sağda yalnızca seçilen bölüm. SMS ve email yan yana görülemez, aynı anda tek metnin yazılışı izlenir.
- **Belge:** Her şey tek sütunda sırayla okunur. **Başlat** ilk ekranda hiç görünmez, hatanın nedeni düzeltileceği yerden uzakta kalır.

## Elenen diğer seçenekler

- **Yalnızca adımlar:** İlk üretimde metinler, pazarlamacı 1. adımdayken görünmeden yazılırdı.
- **SMS ve email'in aynı anda yazılması:** İki paralel AI çağrısı ister. Ortak girdi iki kez ödenir, tek üretim kilidi ve kayıtlı yanıt iki çağrıya bölünür.
- **Hep açık talimat kutuları:** Üç kutu ve altı örnek sürekli görünür, metne kalan yeri daraltırdı.
- **Onay penceresini kaldırmak:** Tarayıcı testinde çift tıklama önce **Kontrole geç**, sonra **Gönderimi başlat** düğmesine bastı. Gönderimi pencere durdurdu.
