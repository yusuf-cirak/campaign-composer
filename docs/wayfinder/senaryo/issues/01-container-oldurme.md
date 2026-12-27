# Container'ı Docker içinden öldürüp geri açma

Type: research
Status: resolved

## Question

Compose içindeki bir container, aynı projedeki başka bir servisi nasıl öldürür, belli süre kapalı tutar ve geri açar? Resmi doküman ve küçük bir denemeyle doğrulanır:

- **Yollar:** Docker soketi, soketin önünde yalnızca izinli çağrıları geçiren bir ara servis ve sokete hiç ihtiyaç duymayan yollar (örneğin ortak PID alanı). Her birinin verdiği gerçek yetki nedir? Yetki tek projeye ve birkaç işleme indirilebilir mi?
- **Kapalı tutma:** `restart: unless-stopped` olan container API ile `kill` edilince kendiliğinden açılır mı? `kill`, `stop`, `pause` ve ağdan ayırma uygulamaya hangi hatayı gösterir (bağlantı reddi, isim bulunamadı, asılı kalma)?
- **Geri dönüş:** Postgres 18 ve Valkey 9 SIGKILL'den sonra kaç saniyede hazır olur, ne kaybolur? `everysec` ayarında son saniyenin kaybı görülür mü?
- **Ortam:** Docker Desktop (Windows, Mac) ve Linux arasında soket yolu ve izin farkı var mı? Mevcut `make test-e2e` soketi nasıl kullanıyor?
- **Kopyalar:** Üç `worker` kopyasından belirli biri nasıl seçilir?

## Answer

Ayrıntı, kaynaklar ve deneme kodu: `research/container-kill` branch'i (`git show research/container-kill:docs/wayfinder/senaryo/research/container-oldurme.md`). Ölçümler Windows'taki Docker Desktop'ta yapıldı.

- **Yetki:** Docker soketini doğrudan bağlamak makinede tam yetkidir; `:ro` bunu değiştirmez. Soketsiz yol yetmez: süreç ya ölmez ya da container hemen geri kalkar.
- **Yetkiyi daraltma:** `tecnativa` proxy container'ı süzemez, `kill` izni makinedeki her container'ı kapsar. `wollomatic/socket-proxy` container adına göre süzer. Etikete bakan yaklaşık 50 satırlık kendi proxy'miz de aynı sınırı verdi ve proje adına bağlı değildir. Seçim "Koşuyu yöneten parça ve yetkisi" ticket'ındadır.
- **Kapalı kalma:** API ile öldürülen container kendiliğinden kalkmaz (305 saniye izlendi). Süreyi sayan parça ölürse servis kapalı kalır; açılışta toparlama gerekir (çıkarım).
- **Uygulamanın gördüğü:** Öldürülen servise açık bağlantı hemen kapanır, yeni bağlantı reddedilmez, asılı kalır (IP ile 20,5 saniye, isimle 6-10 saniye). Bağlanma süresi sınırı olmayan istemci beklemede kalır (çıkarım).
- **Geri dönüş:** Postgres 0,7-0,9 saniyede, 3 milyon yeni satırla 4,5 saniyede; Valkey 0,45-1,7 saniyede hazır oldu. Onaylanan hiçbir kayıt kaybolmadı. Valkey'in son saniye kaybı makine çökmesinde beklenir, bu senaryo onu göstermez (çıkarım).
- **Kopya seçimi:** Compose'un proje, servis ve kopya numarası etiketleri tek container verir. Host adı, container kimliğinin ilk 12 karakteridir.
- **Yan bulgu:** `backend/internal/test/e2e/crash_test.go` sürümsüz Docker API yolu kullanıyor; Docker bunun kaldırılacağını yazıyor.
- **Doğrulanmadı:** Mac, Linux, rootless Docker ve uygulamanın kendi servisleri. Postgres ve Valkey yalnızca 3 saniye kapalı tutuldu.
