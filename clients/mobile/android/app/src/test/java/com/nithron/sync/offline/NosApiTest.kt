package com.nithron.sync.offline

import org.junit.Assert.assertEquals
import org.junit.Test

class NosApiTest {
    @Test
    fun `dav paths encode each segment`() {
        assertEquals("/dav/s1/a%20b/c%23d.txt", NosApi.dav("s1", "a b/c#d.txt"))
        assertEquals("/dav/s1/photos/2026/", NosApi.dav("s1", "photos/2026", dir = true))
        assertEquals("/dav/s1/", NosApi.dav("s1", "", dir = true))
    }

    @Test
    fun `a PROPFIND answer gives the folder's entries, not the folder`() {
        val xml = """<?xml version="1.0" encoding="UTF-8"?><D:multistatus xmlns:D="DAV:">
<D:response><D:href>/dav/s1/photos/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop></D:propstat></D:response>
<D:response><D:href>/dav/s1/photos/2026/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop></D:propstat></D:response>
<D:response><D:href>/dav/s1/photos/a%20b%2Bc.jpg</D:href><D:propstat><D:prop><D:resourcetype/><D:getcontentlength>42</D:getcontentlength></D:prop></D:propstat></D:response>
</D:multistatus>"""
        assertEquals(
            listOf(RemoteEntry("photos/2026", true, 0), RemoteEntry("photos/a b+c.jpg", false, 42)),
            NosApi.parsePropfind(xml, "s1", "photos"),
        )
    }
}
