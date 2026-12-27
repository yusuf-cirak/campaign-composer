# Worker'ın ölüm anını yakalama

Type: grilling
Status: resolved
Blocked by: 01, 02

## Question

Çalışan sistemde worker tam seçilen anda nasıl öldürülür?

- **Anlar:** gönderimden önce, istek yoldayken, provider kabul ettikten sonra, sonuç kaydedilirken. AI yazarken ve alıcılar hazırlanırken ölüm de eklenir mi?
- **Yöntem:** Testler satır kilidi ve provider'ı bekletme kullanıyor (`backend/internal/test/crash_test.go`, D62). Bunlar gerçek sistemde güvenle kullanılabilir mi? Uygulama koduna dal eklenmez.
- **Hedef:** İşi yapan worker nasıl bulunur? Bulunduğu anla öldürüldüğü an arasında iş biterse ne olur?
- **Kanıt:** Ölümün gerçekten seçilen anda olduğu nasıl gösterilir? Anı kaçıran koşu "geçti" sayılmamalıdır.
- **N worker:** Kalan ikisi neden ve ne zaman ölür?

"River'da işin sahibi ve çökme sonrası kurtarma" araştırmasından gelenler:

- İşin sahibi `attempted_by` dizisinin son elemanından bulunur, ama yalnızca iş `running` iken.
- Ölümden sonra satır hâlâ `running` ve kimlik aynıysa isabet kesindir. Bu, "Kanıt" sorusuna aday yanıttır.
- Lider ölümü ayrı bir seçenek olsun mu? Kurtarma süresini değiştiriyor.

## Answer

Kullanıcı 28 Aralık 2026'da onayladı.

1. **Gönderimdeki anlar.** Varsayılan üçüncüsüdür.

   | An | Beklenen davranış | Ölümden sonraki izi |
   |---|---|---|
   | 1. Kişiler seçildi, istek çıkmadı | Provider'a sorulmadan yeniden gönderilir | Bu turdan `sending` satırı ve provider'a gelen istek yok |
   | 2. İstek yolda, provider kabul etmedi | Sorulur, bulunamaz, yeniden gönderilir | Satırlar `sending`, provider isteği aldı ama kabul etmedi |
   | 3. Provider kabul etti, yanıt gelmedi | Sorulur, bulunur, yeniden gönderilmez | Satırlar `sending`, mesaj provider'da kayıtlı |
   | 4. Yanıt geldi, Postgres'e yazılmadı | Valkey'deki kayıttan anlaşılır; sorulmaz, gönderilmez | Satırlar `sending`, mesaj provider'da, kabul kaydı Valkey'de (Valkey açıksa) |

   İki an kendi arızasıyla gelir: "AI yazarken" ve "iptal sürerken". Alıcı hazırlarken ölüm yoktur: hazırlık yaklaşık 0,25 saniye, kurtarması 5 dakikadan uzun sürer ve `TestPrepare_KilledHalfwayLeavesNothingAndStartsAgain` bunu kanıtlar.
2. **Worker dışarıdan bekletilir,** öldüğü doğrulanınca bekletme bırakılır. Uygulama koduna dal girmez (D62).
   - 2 ve 3. an: mock provider yanıtı bekletir. 2. anda, bağlantısı kopan isteği kabul etmez.
   - 1. an ve iptal: yönetici yalnızca kendi kampanyasının `campaign_channels` satırını kilitler. İş, kilitten sonra başlamış olmalıdır; yoksa önceki turun kaydı vurulabilir.
   - 4. an: önce provider bekletir, sonra yönetici satırı kilitler, sonra provider yanıtı bırakır.
   - Kilidi Postgres en geç 5 saniyede keser; yönetici ölse de takılı kalmaz. Provider bekletmesi istemcinin 10 saniyelik sınırından kısadır.
3. **İsabet kanıtı:** İş hâlâ `running` ve `attempted_by` son elemanı ölen worker'dır; ayrıca tablodaki iz vardır. İkisi birden yoksa arıza "denenmedi" olur ve nedeni yazılır. Kendiliğinden tekrar edilmez.
4. **Birden çok worker:** Önce işi yapan, hemen ardından diğerleri ölür; hepsi aynı süre kapalı kalır. İki worker seçildiyse ikincisi River lideridir (lider zaten işi yapan ise kalan herhangi biri). Lider için ayrı seçenek yoktur, çünkü kurtarma süresinin üst sınırı değişmedi; liderin ölüp ölmediği kanıtta yazar.
5. **Kanal:** SMS veya email seçilir. 2,5 dakika sözü iki kanalda da aranır, çünkü aynı worker diğer kanalın işini de yapıyor olabilir.
6. **"Yarım iş, kayıt da yok"** birleşiminde önce Valkey, sonra 4. anda worker ölür. 3. anda worker yanıtı almadığı için Valkey'e zaten kayıt yazmaz.
7. **AI yazarken ölüm:** Üretim en geç 3 dakikada yeniden başlar. River uzun işi kurtarmak için işin zaman sınırını da bekler; hesaplanan üst sınır 2,6 dakikadır, ölçülmedi. İlk koşularda ölçülür.
