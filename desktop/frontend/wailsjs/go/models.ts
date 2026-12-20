export namespace config {
	
	export class Config {
	    server_url: string;
	    api_key: string;
	    show_ball: boolean;
	    layout_mode: string;
	    glass_enabled: boolean;
	    glass_blur: boolean;
	    opacity: number;
	    reverse_append: boolean;
	    ui_theme: string;
	    always_on_top: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.server_url = source["server_url"];
	        this.api_key = source["api_key"];
	        this.show_ball = source["show_ball"];
	        this.layout_mode = source["layout_mode"];
	        this.glass_enabled = source["glass_enabled"];
	        this.glass_blur = source["glass_blur"];
	        this.opacity = source["opacity"];
	        this.reverse_append = source["reverse_append"];
	        this.ui_theme = source["ui_theme"];
	        this.always_on_top = source["always_on_top"];
	    }
	}

}

export namespace main {
	
	export class docView {
	    id: string;
	    title: string;
	    type: string;
	    content: string;
	
	    static createFrom(source: any = {}) {
	        return new docView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.type = source["type"];
	        this.content = source["content"];
	    }
	}
	export class saveResult {
	    ok: boolean;
	    document_id?: string;
	    message: string;
	    created?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new saveResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.document_id = source["document_id"];
	        this.message = source["message"];
	        this.created = source["created"];
	    }
	}
	export class searchHit {
	    id: string;
	    title: string;
	    type: string;
	    snippet?: string;
	
	    static createFrom(source: any = {}) {
	        return new searchHit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.type = source["type"];
	        this.snippet = source["snippet"];
	    }
	}

}

export namespace platform {
	
	export class Capabilities {
	    tray: boolean;
	    global_hotkey: boolean;
	    floating_ball: boolean;
	    clipboard_read: boolean;
	    background_tray: boolean;
	    notes: string;
	
	    static createFrom(source: any = {}) {
	        return new Capabilities(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tray = source["tray"];
	        this.global_hotkey = source["global_hotkey"];
	        this.floating_ball = source["floating_ball"];
	        this.clipboard_read = source["clipboard_read"];
	        this.background_tray = source["background_tray"];
	        this.notes = source["notes"];
	    }
	}

}

