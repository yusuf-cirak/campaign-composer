# Test modu yalnızca hazır örnekleri yanıtlar

Mock LLM hazır örnek istekleri ve örnek talimatları yanıtlar. Başka metni API, üretim satırı açmadan reddeder.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D37.

## Elenen seçenekler

- **Talimat kutularını kapatmak:** API key'i olmayan biri talimatla düzeltmeyi hiç deneyemezdi.
- **Her talimata hazır bir sonuç dönmek:** "Kadınları çıkar" yazan kişi alakasız bir değişiklik görür ve bunu AI hatası sanırdı.
- **Reddi mock LLM'e bırakmak:** Üretim `failed` olur ve hiçbir zaman işe yaramayacak **Tekrar dene** düğmesi çıkardı. Geçmişte boş yere bir kampanya da kalırdı.
- **Örnekleri arayüzde ayrıca tutmak:** Bir kelime değişince ekrandaki örnek test modunda reddedilirdi.

Bilinen bedel: Eşleşme birebirdir. Örneğin tek harfini değiştiren kişi de ret mesajını görür.
