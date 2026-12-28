# Otomatik testler

Type: grilling
Status: resolved
Blocked by: 04, 05, 08, 09

## Question

Aynı senaryo tanımı ekrandan ve `make test-e2e` ile nasıl çalışır?

- Hangi senaryolar `make test-e2e` içinde koşar? Süresi bugün yaklaşık 5 dakika; üst sınır ne olur?
- `TestCrash_ChannelsGoOnWithinTwoMinutes` ortak tanıma mı geçer? `make test` içindeki çökme testleri aynen kalır mı?
- Koşuyu yöneten parçanın kendi testleri: yarıda ölmesi, izin verilmeyen ad ve süre, başka siteden gelen istek.
- Denetimin hatayı yakaladığını gösteren test: bilerek bozulan sistemde ✗ çıkmalıdır.
- Playwright kullanılmaz; ekran testleri jsdom'da kalır.

"Provider arızalarının birleştirilmesi" kararından gelenler:

- Kanıtlanacaklar: süresi dolan arıza ve plan kendiliğinden biter; aynı plan ikinci kez etki etmez; bekletilen istek bağlantı kopunca kaydedilmez; gerçek container ölümünde bağlantının koptuğu görülür.

"Sözlerin denetlenmesi ve kanıt" kararından gelenler:

- Her sözün bir bozma testi vardır: sağlam kanıt tek yerinden bozulur, yalnızca o söz ✗ olur. Bozma testi olmayan sözün eklenmesini ne engeller?
- Son izin kontrolü ve provider'a sorma adımı birer kez elle kaldırılıp gerçek koşunun ✗ verdiği görülür. Bu kalıcı test değildir; yukarıdaki "bilerek bozulan sistem" sorusunu yanıtlar.

## Answer

Kullanıcı 29 Aralık 2026'da onayladı.

1. **`make test-e2e` üç koşu çalıştırır:**

   | Koşu | Kanıtladığı yol |
   |---|---|
   | Kesintide ölen worker (503 ve 2 `worker`) | Provider planı, Docker kapısı, 2,5 dakika sözü |
   | `api` ölümü, 30 sn | `api` yokken koşunun ve ekran akışının sürmesi |
   | Bozuk AI yanıtı | Sahte AI ve gerçek AI istemcisi |

   30 saniyelik `api` ölümü yalnızca teste ait bir tanımdır: ekranda ve "Hepsini çalıştır"da yoktur, çünkü "Sonuçları kaçıran `api`" aynı arızayı 5 dakikayla dener.

   Tahmini toplam 9-10 dakika, hedef üst sınır 12 dakikadır. Go testinin sınırı 15 dakikaya çıkar; bugün ayar yok, Go 10 dakikada keser. Kalan senaryolar ekrandaki "Hepsini çalıştır"dadır. `README.md`'deki süre güncellenir.
2. **Ortak tanım yöneticinin kodundadır.** Test, ekranla aynı yoldan (`/api/scenario/`) senaryonun kimliğini yollar ve sonucu okur. Beklenen ✓'dir; ✗ ve "denenmedi" testi düşürür, nedeni yazılır. Kendiliğinden tekrar yoktur, çünkü tekrar gerçek bir hatayı gizleyebilir.
3. **Eski çökme testleri:** `TestCrash_ChannelsGoOnWithinTwoMinutes` ve kendi Docker kodu silinir, yerini ilk koşu alır. `make test` içindeki çökme testleri kalır: tam anı satır kilidiyle yakalarlar ve kısadırlar.
4. **Yöneticinin ölmesi:** `make test-e2e`'nin ilk koşusunda yönetici gerçekten öldürülür, koşu yine ✓ ile biter. `make test` içinde "yapılacak" yazılıp "yapıldı" yazılmadan ölme her adım türü için denenir; arıza ikinci kez verilmez.
5. **Docker kapısı** `make test` içinde gerçek Docker ve geçici container'larla sınanır: listede olmayan ad ve süre reddedilir, başka Compose projesine dokunulmaz, ölüp dönen kapı kapalı servisi açar. Kapalı servis varken `docker compose down` bir kez elle denenir, sonucu uygulama ticket'ına yazılır.
6. **Bozma testi zorunluluğu:** Test, koddaki söz listesini dolaşır; bozma örneği olmayan sözde düşer. Bozulan kanıtta yalnızca o sözün ✗ olduğunu da denetler. Son izin kontrolü ve provider'a sorma adımının kaldırılması elle bir kez yapılır.
7. **Kalanlar `make test` içindedir:**
   - **Provider planı:** Süresi dolan arıza ve plan biter, aynı plan ikinci kez etki etmez, bağlantısı kopan bekletilmiş istek kaydedilmez. Gerçek container ölümünde bağlantının koptuğu ilk koşuda görülür.
   - **Güvenlik:** Yabancı `Origin` ve `Host` reddedilir; `make test-e2e` içinde nginx üzerinden de bir kez denenir.
   - **Ekran:** jsdom. Go testinin ürettiği örnek yanıtlar aynı Zod şemasından geçer. Kurulum, süren koşu, `api` ölü, Docker yok ve dört sonuç ayrı denenir.

**Ölüm anı** (kullanıcı 29 Aralık 2026'da onayladı): "Kesintide ölen worker" senaryosunda 503 SMS'te sürer, `worker` email gönderirken üçüncü anda ölür. 503 dönen kanalda hiçbir istek kabul edilmediği için bu an orada yakalanamaz, koşu "denenmedi" olurdu. Genel kural [Senaryo listesi ve sözleri](03-senaryo-listesi.md) ticket'ındadır.
