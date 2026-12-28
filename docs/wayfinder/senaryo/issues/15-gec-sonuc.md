# Eski worker'ın geç yazdığı sonuç

Type: research
Status: resolved

## Question

Postgres 60 saniyeden uzun kapalı kalırsa, eski worker'ın geç yazdığı iş sonucu, işin yeni denemesini bitmiş gösterebilir mi?

"River'da işin sahibi ve çökme sonrası kurtarma" araştırması bunu River'ın kaynak kodundan çıkardı, ama üretmedi.

- Uygulamanın gerçek işleriyle ve gerçek Postgres ile üretilir: gönderim, alıcı hazırlama, AI üretimi, webhook işleme.
- Olursa ne bozulur: zincir kopar mı, kişi işsiz kalır mı, mesaj iki kez gider mi? 5 saniyelik yedek iş bunu toparlar mı?
- Hata görülürse düzeltme seçenekleri yazılır. Karar kullanıcınındır, çünkü D15 ve D19'u etkileyebilir.

## Answer

Evet, olabiliyor. 28 Aralık 2026'da uygulamanın gerçek işleriyle üretildi. Rapor ve deneme kodu: `research/late-result` dalı, `docs/wayfinder/senaryo/research/gec-sonuc.md`.

- **Neden:** River sonucu yazarken yalnızca işin kimliğine ve `running` durumuna bakar, kaçıncı deneme olduğuna bakmaz.
- **En kolay yolu:** Tek worker Postgres bağlantısını 60 saniyeden uzun kaybeder, diğerleri kaybetmez. Postgres'in tamamen öldüğü denemelerde görülmedi (108 işte 0); yarışın ilk adımı 5 gönderim işinde orada da oluştu.
- **AI üretimi:** Asıl zarar. Geç gelen hata üretimi "yarıda kaldı" diye bitirir ve ödenmiş yanıt atılır. 5 saniyelik iş toparlamaz.
- **Gönderim:** Geç başarı zinciri koparır, 5 saniyelik iş yeniden başlatır. Geç hatada iki tur yan yana çalışır; 450 kişiye 450 mesaj gitti.
- **Alıcı hazırlama:** Zararsız. **Webhook:** 5 saniyelik iş toparlar.
- **Bilinmeyen:** Gerçekte ne sıklıkta olduğu. Deneme, yeni işi çalışır halde tuttu.

Çözüm seçimi: [Geç gelen iş sonucunun AI üretimini bozması](19-gec-sonuc-cozumu.md).
