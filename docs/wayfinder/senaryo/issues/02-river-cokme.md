# River'da işin sahibi ve çökme sonrası kurtarma

Type: research
Status: resolved

## Question

River v0.51.3'te, kaynak koddan ve gerçek Postgres ile küçük bir denemeyle doğrulanır:

- **İşin sahibi:** Çalışan bir işin hangi worker container'ında olduğu Postgres'ten kesin olarak bulunabilir mi? (`attempted_by`, varsayılan client kimliği, container'ın host adı.)
- **Lider ölürse:** Yarım kalan işleri kurtaran ve periyodik işleri başlatan lider worker ölünce yeni lider ne kadar sürede seçilir? Kurtarma süresi 79-81 saniyelik ölçümün üstüne çıkar mı? D19 ve `make test-e2e` iki dakikanın altını söz veriyor.
- **Süreler:** Bir, iki veya üç worker 30 sn, 1 dk ve 5 dk yok olunca beklenen kurtarma aralığı nedir?
- **Postgres gidip gelirse:** River client'ı 30 sn, 1 dk ve 5 dk kesintiden sonra kendiliğinden toparlar mı, süreç kapanır mı? Kesinti sırasında çalışan işin sonucu ne olur?

## Answer

Ayrıntı, kaynaklar ve deneme kodu: `research/river-crash` branch'i (`git show research/river-crash:docs/wayfinder/senaryo/research/river-cokme.md`). Uygulamanın River ayarları gerçek Postgres 18 ve sahte işle denendi; süreler ±3 saniyedir.

- **İşin sahibi:** İş `running` iken `attempted_by` dizisinin son elemanı worker'ın host adını, yani container'ını verir. Tur yaklaşık 1 saniye sürdüğü için "bul, sonra öldür" boşa vurabilir (çıkarım). Öldürdükten sonra satır hâlâ `running` ve kimlik aynıysa isabet kesindir.
- **Lider ölürse:** Yeni lider 8-21 saniyede seçildi. Yarım kalan iş 78-94 saniyede, lider olmayan worker ölünce 64-94 saniyede yeniden başladı (12'şer tur).
- **İki dakika sözü her durumda tutmaz:** İşte en az 4 hata birikmişse 119,7 saniye ölçüldü, üst sınır yaklaşık 125 saniyedir (çıkarım). Liderler üst üste ölürse iki dakika aşılır (çıkarım).
- **Bir veya iki worker ölürse:** Kurtarma 60-95 saniyedir, kesinti süresine bağlı değildir. 1 ve 5 dakika ayrıca denenmedi.
- **Üç worker birden ölürse:** 30 saniyelik kesintide 65-71, 1 dakikalıkta 64-67, 5 dakikalıkta 302-307 saniye. 1 ve 5 dakikada iş, worker'lar döndükten 2-9 saniye sonra başladı.
- **Postgres gidip gelirse:** River durmadı, hiçbir worker kapanmadı (64 gözlem). Kesintide biten işin sonucu dönüşten en geç 6,2 saniye sonra yazıldı. Lider en geç 27 saniyede döndü; hesaba göre 70-75 saniye olabilir. Postgres yokken açılan worker hata verip kapanır, Docker onu artan aralıkla yeniden dener.
- **D19 eksik:** "1-1,5 dakika" üç worker birden yokken ve hatası birikmiş işte tutmaz. "5 saniyede bir yedek" lider yokken çalışmaz; 80 turun üçünde 65-90 saniye gecikti.
- **Olası hata (çıkarım, görülmedi):** River sonucu yazarken deneme numarasına bakmaz. "Eski worker'ın geç yazdığı sonuç" ticket'ında denenir.
- **Doğrulanmadı:** Gerçek gönderim, art arda lider ölümü, worker ile Postgres'in birlikte ölmesi.
