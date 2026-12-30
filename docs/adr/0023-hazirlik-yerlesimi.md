# Hazırlık ekranı tek ekrandır

Yerleşimler aynı örnek kampanyayla, tarayıcıda çalışan taslaklarla karşılaştırıldı.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D50.

## Elenen yerleşimler

- **Adım (30 Aralık 2026'ya kadar kullanıldı):** Önce canlı yazım, sonra Kitle, Mesajlar ve Kontrol adımları. Kullanımda aynı metin üç kez görülüyor ve iki ayrı yerde düzenlenebiliyordu. Adımlara özel olan yalnızca kapalı adresler, kanal anahtarları ve uyarı listesiydi.
- **Ortak komut kutusu:** Altta tek talimat kutusu. Her seferinde hedef seçtirir; hedefi AI'a buldurmak ek çağrı, yani ek para demektir.
- **Solda sohbet, sağda önizleme:** Aynı metin iki yerde görünür, kitle, SMS ve email'in ayrı talimatlarına (D8) uymaz.
- **Masa'nın ilk hali:** Kitle üstte, SMS ve email altında yan yana. 1366×768 ekranda email'in gövdesi alt çubuğun altında kalıyor, telefonda sayfa yaklaşık 3,5 ekran sürüyordu. Bugünkü ekran üç kartı yan yana koyar ve uzun metni kartın içinde kaydırır; telefonda sayfa yine uzundur.
- **Odak:** Solda bölüm listesi, sağda yalnızca seçilen bölüm. SMS ve email yan yana görülemez, aynı anda tek metnin yazılışı izlenir.
- **Belge:** Her şey tek sütunda sırayla okunur. **Başlat** ilk ekranda hiç görünmez, hatanın nedeni düzeltileceği yerden uzakta kalır.

## Elenen diğer seçenekler

- **SMS ve email'in aynı anda yazılması:** İki paralel AI çağrısı ister. Ortak girdi iki kez ödenir, tek üretim kilidi ve kayıtlı yanıt iki çağrıya bölünür.
- **Hep açık talimat kutuları:** Üç kutu ve altı örnek sürekli görünür, metne kalan yeri daraltırdı.
- **Onay penceresini kaldırmak:** Giden mesaj geri alınamaz; tek yanlış tıklama binlerce kişiye mesaj yollardı. Uyarıların toplu listesi de bu penceredir.
